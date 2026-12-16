import re,sys
def load(fn,runs):
    d={}
    for l in open(fn):
        m=re.match(r'\s*([\d.]+)(ms|s)\s+[\d.]+%\s+[\d.]+%\s+([\d.]+)(ms|s)\s+[\d.]+%\s+(.*)',l)
        if not m: continue
        f=float(m[1])*(1000 if m[2]=='s' else 1); c=float(m[3])*(1000 if m[4]=='s' else 1)
        d[m[5].strip()]=(f/runs,c/runs)
    return d
k=load('/tmp/k.top',41); g=load('/tmp/g.top',121)
def norm(n):
    n=n.replace(' (inline)','').replace(' (partial-inline)','')
    m=re.match(r'github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/check\.(?:Ctx_)?(\w+)$',n)
    if m: return m[1][0].lower()+m[1][1:]
    m=re.match(r'github.com/Cloud-Limo/kogo/check\.(?:\(\*checker\)\.)?(\w+)$',n)
    if m: return m[1]
    return None
K={};G={}
for n,v in k.items():
    x=norm(n)
    if x: K[x]=max(K.get(x,(0,0)),v,key=lambda t:t[1])
for n,v in g.items():
    x=norm(n)
    if x: G[x]=max(G.get(x,(0,0)),v,key=lambda t:t[1])
rows=sorted(set(K)|set(G),key=lambda x:-(K.get(x,(0,0))[1]))
print("%-22s %8s %8s %6s   %8s %8s"%("fun","kogo cum","go cum","ratio","kogo flat","go flat"))
for x in rows[:int(sys.argv[1]) if len(sys.argv)>1 else 60]:
    a=K.get(x,(0,0)); b=G.get(x,(0,0))
    print("%-22s %8.1f %8.1f %6s   %8.1f %8.1f"%(x,a[1],b[1],"%.1f"%(a[1]/b[1]) if b[1] else "-",a[0],b[0]))
