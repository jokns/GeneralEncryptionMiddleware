from cryptography.hazmat.primitives.ciphers import Cipher,algorithms,modes
import secrets,base64,urllib.request as http,urllib.error,json
def run(path,body=None,cookie=False,origin=False,expect=200):
 iv=secrets.token_hex(8)
 data=path.encode()
 n=16-len(data)%16
 enc=Cipher(algorithms.AES(b'0123456789abcdef'),modes.CBC(iv.encode())).encryptor()
 wire=base64.urlsafe_b64encode(base64.b64encode(enc.update(data+bytes([n])*n)+enc.finalize())).decode()
 h={'X-IV':iv,'X-Gateway-Client-IP':'203.0.113.3','X-Forwarded-For':'192.0.2.80','CF-Connecting-IP':'192.0.2.81'}
 if cookie:h['Cookie']='atlas_device=demo.synthetic'
 if origin:h['Origin']='https://browser.example'
 req=http.Request('http://127.0.0.1:18354/gw/'+wire,headers=h,data=body)
 try:
  with http.build_opener(http.ProxyHandler({})).open(req,timeout=5) as r:
   assert r.status==expect
   v=json.load(r)
   assert v['peer']==v['source']=='127.0.0.1' and v['origin']==origin
   if path=='/auth/login':assert len(r.headers.get_all('Set-Cookie'))==2 and v['platform']=='test'
   return v
 except urllib.error.HTTPError as e:
  assert e.code==expect,(e.code,e.read()[:50])
run('/auth/login',b'atlas_device_v1=test')
run('/auth/login',b'atlas_device_v1=test',origin=True)
assert run('/auth/device/refresh',b'id=x&refresh=y&next=z')['form']==['id','refresh','next']
t=run('/getuserinfo',cookie=True)['ticket']
from concurrent.futures import ThreadPoolExecutor
def download(_):
 v=run('/link/'+t+'?clash=1&k=a%2Bb')
 assert v['query']=='clash=1&k=a%2Bb' and v['identity']==1
with ThreadPoolExecutor(6) as pool:list(pool.map(download,range(6)))
run('/api/v1/app/applogin',expect=404)
print('PASS synthetic login x2, refresh x1, ticket x1, parallel downloads x6, partner isolation x1')
