package main

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
)

func TestPickedCopyRejectsSameNameReplacement(t *testing.T) {
 for _, when := range []string{"before-plan","after-plan"} {
  t.Run(when,func(t *testing.T) {
   dir:=t.TempDir()
   dst:=t.TempDir()
   a:=filepath.Join(dir,"A.jpg")
   c:=filepath.Join(dir,"C.jpg")
   put:=func(path,value string){ t.Helper(); if e:=os.WriteFile(path,[]byte(value),0600);e!=nil{t.Fatal(e)} }
   put(a,"old");put(c,"yes")
   stamp,e:=os.Stat(a);if e!=nil{t.Fatal(e)}
   replace:=func(){put(a,"new"); if e:=os.Chtimes(a,stamp.ModTime(),stamp.ModTime());e!=nil{t.Fatal(e)}}
   host:="127.0.0.1:7770"
   h:=routes(host,"abc",dir,nil)
   call:=func(endpoint string,p any)map[string]any{
    t.Helper(); b,e:=json.Marshal(p);if e!=nil{t.Fatal(e)}
    q:=httptest.NewRequest("POST","http://"+host+"/abc/api/"+endpoint,bytes.NewReader(b));q.Header.Set("Origin","http://"+host)
    w:=httptest.NewRecorder();h.ServeHTTP(w,q);if w.Code!=200{t.Fatalf("%s %d %s",endpoint,w.Code,w.Body)}
    var ans map[string]any; if e=json.Unmarshal(w.Body.Bytes(),&ans);e!=nil{t.Fatal(e)};return ans
   }
   digest:=func(s string)string{h:=sha256.Sum256([]byte(s));return hex.EncodeToString(h[:])}
   pickedA:=call("pick/identity",map[string]string{"dir":dir,"name":"A.jpg"})["sha256"]
   pickedC:=call("pick/identity",map[string]string{"dir":dir,"name":"C.jpg"})["sha256"]
   if pickedA!=digest("old") || pickedC!=digest("yes"){t.Fatal("selection identity not anchored to actual source bytes")}
   p:=map[string]any{"op":"copy","dir":dir,"destination":dst,"names":[]string{"A.jpg","C.jpg"},"pickSHA":[]any{pickedA,pickedC}}
   if when=="before-plan"{replace()}
   p["token"]=call("batch/plan",p)["token"]
   if when=="after-plan"{replace()}
   if got:=call("batch/run",p)["ok"];got!=float64(1){t.Fatalf("expected only C publication, got %v",got)}
   if _,e=os.Stat(filepath.Join(dst,"A.jpg"));!os.IsNotExist(e){t.Fatal("replacement A published")}
   if out,e:=os.ReadFile(filepath.Join(dst,"C.jpg"));e!=nil||string(out)!="yes"{t.Fatal("C not preserved",e)}
  })
 }
}
