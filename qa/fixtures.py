"""No personal photos: deterministic geometry and actual ICC inputs only."""
import argparse, hashlib, io, pathlib, struct, zipfile
from PIL import Image, ImageCms, ImageDraw, ImageOps
p=argparse.ArgumentParser()
p.add_argument('--out', type=pathlib.Path, required=True)
p.add_argument('--display-zip', type=pathlib.Path, required=True)
p.add_argument('--cmyk-icc', type=pathlib.Path, required=True)
p.add_argument('--allow-local-cmyk', action='store_true',help='local dry-run only; remote must use pinned CC0 blob')
a=p.parse_args(); d=a.out; d.mkdir(parents=True,exist_ok=True)
def sha(b):return hashlib.sha256(b).hexdigest()
z=a.display_zip.read_bytes()
assert sha(z)=='9e4bd457d5493382c34a852e9747f69a6a4fff45462f422dfb59e6051dcf1613'
profile=zipfile.ZipFile(io.BytesIO(z)).read('Display P3.icc')
assert sha(profile)=='20789fdbea9835251a4f0796c8bf45cbd964896044886540da21ffc7457af0ab'
(d/'display-p3.icc').write_bytes(profile)
w,h=320,240
planes=[b''.join(struct.pack('>H',v) for v in row)*h for row in ([0x89A1]*(w//2)+[0x89F0]*(w//2),[0x3142]*w,[0xAFF4]*w)]
resource=b'8BIM'+struct.pack('>H',1039)+b'\0\0'+struct.pack('>I',len(profile))+profile+b'\0'*(len(profile)%2)
psd=struct.pack('>4sH6xHIIHH',b'8BPS',1,3,h,w,16,3)+struct.pack('>II',0,len(resource))+resource+struct.pack('>IH',0,0)+b''.join(planes)
assert sha(psd)=='3b9de1a9324b7564876f70acff2c491ff6556809be89a84b00577c8b93fc78d2'
(d/'display-p3.psd').write_bytes(psd)
# Explicitly 40x24 pixel input with EXIF rotate 90, photographed date.
im=Image.new('RGB',(40,24))
for y in range(24):
 for x in range(40): im.putpixel((x,y),(50+x*4,20+y*6,60+x*3))
ex=Image.Exif();ex[274]=6;ex[306]='2024:04:05 06:07:08';ex[34665]={36867:'2024:04:05 06:07:08'}
im.save(d/'oriented-rgb.jpg',quality=97,icc_profile=profile,exif=ex)
with Image.open(d/'oriented-rgb.jpg') as check:
 assert ImageOps.exif_transpose(check).size==(24,40)
 assert check.info['icc_profile']==profile and check.getexif()[274]==6
 assert check.getexif().get_ifd(34665)[36867]=='2024:04:05 06:07:08'
# Pinned CC0 CGATS001Compat-v2-micro source; must map CMYK to RGB independently.
cmyk=a.cmyk_icc.read_bytes();git=hashlib.sha1(f'blob {len(cmyk)}\0'.encode()+cmyk).hexdigest()
assert a.allow_local_cmyk or (git=='b5a73495bfc7509837b300800d8197d94e83fab7' and len(cmyk)==8464 and sha(cmyk)=='73e1ba37d2bad5bab2a964f40a9eed96209666efc067c3322626214bbef234a0')
assert cmyk[16:20]==b'CMYK'
patch=Image.new('CMYK',(240,160))
draw=ImageDraw.Draw(patch)
for i,color in enumerate([(0,255,255,0),(255,0,255,0),(255,255,0,0)]):draw.rectangle((i*80,0,(i+1)*80-1,159),fill=color)
patch.save(d/'cmyk-patches.jpg',quality=98,icc_profile=cmyk)
with Image.open(d/'cmyk-patches.jpg') as check:
 out=ImageCms.profileToProfile(check,ImageCms.ImageCmsProfile(io.BytesIO(cmyk)),ImageCms.createProfile('sRGB'),renderingIntent=0,outputMode='RGB')
 colors=[out.getpixel((x,80)) for x in (40,120,200)]
 r,g,b=colors
 assert r[0]>=r[1]+35 and g[1]>=g[2]+35 and b[2]>=b[0]+35, colors
 print('INDEPENDENT_LCMS_CMYK',colors)
for name in ['display-p3.icc','display-p3.psd','oriented-rgb.jpg','cmyk-patches.jpg']:
 print('FIXTURE',name,sha((d/name).read_bytes()))
if a.allow_local_cmyk:print('LOCAL_CMYK_DRY_RUN_ONLY; not CC0 remote pin')
