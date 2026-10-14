#!/usr/bin/env python3
"""Core RPC recovery smoke with synthetic IPA and a fake store; no Apple or USB."""
import argparse, json, os, plistlib, queue, subprocess, tempfile, threading, time, zipfile
from pathlib import Path

STUB='''#!/usr/bin/env python3
import json, os, shutil, sys
args=sys.argv[1:]
command=next((a for a in args if a in ('auth','version','download','purchase')),None)
with open(os.environ['NAGA_RECOVERY_LEDGER'],'a') as log: log.write((command or 'other')+'\\n')
if command=='auth':
 print(json.dumps({'email':'fixture@example.invalid','directory_services_id':'123','store_front':'143480-1,34'}))
elif command=='version':
 if 'meta' in args: print(json.dumps({'bundle_short_version':'1.2','minimum_os_version':'16.0','extra':{'softwareVersionBundleId':'com.naga.fixture'}}))
 else: print(json.dumps({'app_id':985746746,'app_name':'Fixture','bundle_id':'com.naga.fixture','latest_external_version_id':'123','versions':[{'external_version_id':'123','version_string':'1.2'}]}))
elif command=='download':
 if '--purchase' in args: raise SystemExit(7)
 dest=args[args.index('-o')+1]
 print('Requesting recovery info... synthetic-private-data',file=sys.stderr,flush=True)
 print('Preparing download authorization... synthetic-private-data',file=sys.stderr,flush=True)
 shutil.copyfile(os.environ['NAGA_RECOVERY_FIXTURE'],dest)
 print('Patching IPA...',file=sys.stderr,flush=True)
else: raise SystemExit(8)
'''

def require(value):
 if not value: raise RuntimeError('RECOVERY_RPC_CONTRACT_FAILED')

def main():
 parser=argparse.ArgumentParser(description=__doc__)
 parser.add_argument('--core-binary',type=Path,required=True)
 args=parser.parse_args()
 os.umask(0o077)
 with tempfile.TemporaryDirectory(prefix='naga-recovery-smoke-') as name:
  root=Path(name); tool=root/'ipatool'; tool.write_text(STUB);tool.chmod(0o700)
  fixture=root/'fixture.ipa'
  with zipfile.ZipFile(fixture,'w') as z:
   z.writestr('Payload/Fixture.app/Info.plist',plistlib.dumps({'CFBundleIdentifier':'com.naga.fixture','CFBundleShortVersionString':'1.2','MinimumOSVersion':'16.0','CFBundleSupportedPlatforms':['iPhoneOS']}))
   z.writestr('Payload/Fixture.app/SC_Info/Fixture.sinf',b'synthetic-license')
  frames=queue.Queue(); events=[]
  env=dict(os.environ,XDG_STATE_HOME=str(root/'state'),NAGA_RECOVERY_LEDGER=str(root/'commands'),NAGA_RECOVERY_FIXTURE=str(fixture))
  process=subprocess.Popen([str(args.core_binary.resolve()),'--ipatool',str(tool),'--ios',str(root/'disabled-ios'),'--apple-bridge',str(root/'disabled-bridge'),'--log-file',str(root/'core.log')],env=env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
  def pump():
   for line in process.stdout:
    frame=json.loads(line)
    if 'id' in frame: frames.put(frame)
    elif 'event' in frame: events.append(frame)
  reader=threading.Thread(target=pump,daemon=True); reader.start()
  ident=0
  def call(method,params):
   nonlocal ident
   ident+=1
   process.stdin.write(json.dumps({'id':ident,'method':method,'params':params}).encode()+b'\n');process.stdin.flush()
   frame=frames.get(timeout=10);require(frame.get('id')==ident and frame.get('ok'))
   return frame['result']
  try:
   found=call('app.lookup',{'query':'985746746','kind':'app_id'})
   require(found['results'][0]['name']=='Fixture' and found['results'][0]['bundle_id']=='com.naga.fixture')
   versions=call('app.versions',{'app_id':985746746})
   require(versions['versions'][0]['external_version_id']=='123')
   meta=call('app.versionMeta',{'app_id':985746746,'version_id':'123'})
   require(meta['minimum_os_version']=='16.0')
   started=call('download.start',{'app_id':985746746,'version_id':'123','expect_version':'1.2'})
   deadline=time.monotonic()+15
   done=None
   while time.monotonic()<deadline:
    done=next((e for e in events if e['event']=='download.done'),None)
    if done:break
    time.sleep(.02)
   require(done is not None)
   params=done['params'];require(params['job']==started['job_id'] and params['bundle_id']=='com.naga.fixture' and params['version']=='1.2')
   package=Path(params['path']);require(package.is_relative_to(root/'state'))
   sidecar=json.loads(Path(str(package)+'.json').read_text());require(sidecar.get('email')=='fixture@example.invalid')
   stages=[e['params']['stage'] for e in events if e['event']=='download.stage']
   require('recovery' in stages and 'authorization' in stages and 'patch' in stages)
   public=[e for e in events if e['event']=='download.stage']
   require('synthetic-private-data' not in json.dumps(public))
   commands=(root/'commands').read_text().splitlines();require(commands.count('download')==1 and 'purchase' not in commands)
   print(json.dumps({'lookup_ok':True,'versions_ok':True,'metadata_ok':True,'recovery_progress_ok':True,'license_package_done':True,'owner_preserved':True,'download_commands':1,'purchase_commands':0,'usb_commands':0}))
  finally:
   if process.poll() is None:
    process.stdin.close()
    try:process.wait(timeout=10)
    except subprocess.TimeoutExpired:process.kill();process.wait(timeout=5)
   reader.join(timeout=2);process.stderr.read()

if __name__=='__main__':main()
