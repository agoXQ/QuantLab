import subprocess,tempfile,os,secrets,json,time,sys,pathlib
with tempfile.TemporaryDirectory() as d:
 token={'ActiveKeyID':'test','Keys':[{'ID':'test','Secret':secrets.token_hex(32)}],'Issuer':'quantlab.user'}
 configs={'user':dict(Name='user.rpc',ListenOn='127.0.0.1:18272',HttpPort=18273,Token=token),'training':dict(Name='training.rpc',ListenOn='127.0.0.1:18274',MarketData={'Mode':'sample'}),'gateway':dict(HttpPort=18275,Token=token,User={'Endpoints':['127.0.0.1:18272']},Training={'Endpoints':['127.0.0.1:18274']})}
 procs=[]
 try:
  for k,v in configs.items():
   cfg=pathlib.Path(d,k+'.json')
   cfg.write_text(json.dumps(v))
   procs.append(subprocess.Popen(['/Users/agoxq/Documents/Project/QuantLab/bin/'+k,'-f',str(cfg)],env=dict(os.environ,QUANTLAB_HTTP_HOST='127.0.0.1'),stdout=open(d+'/'+k+'.log','w'),stderr=subprocess.STDOUT,cwd=d))
  time.sleep(2)
  for k,p in zip(configs,procs):
   if p.poll()!=None: print(k,open(d+'/'+k+'.log').read()[-420:]);sys.exit(1)
  sys.exit(subprocess.call(['node',sys.argv[1]]))
 finally:
  for p in procs:p.terminate()
  for p in procs:p.wait(timeout=10)
