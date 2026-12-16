# Scratch for DEV-1837: the emitted Go passes Ctx, the checker's
# receiver, by pointer, as an emitter would a large data class.
import re,sys
sys.setrecursionlimit(100000)
p='/home/agent/kogo/selfhost/out/internal/selfhost/check/kogo.go'
s=open(p).read()
s=re.sub(r'func Ctx_(\w+)\(this_ Ctx\b', r'func Ctx_\1(this_ *Ctx', s)
s=re.sub(r'(\bt\d+) := this_\n', r'\1 := *this_\n', s)
s=re.sub(r'(\b\w+_) = this_\n', r'\1 = *this_\n', s)
s=re.sub(r'return this_\n', r'return *this_\n', s)
call=re.compile(r'\bCtx_\w+\(')
def argend(s,j):
    depth=0;k=j
    while k<len(s):
        c=s[k]
        if c in '([{': depth+=1
        elif c in ')]}':
            if depth==0: return k
            depth-=1
        elif c==',' and depth==0: return k
        elif c=='"':
            k+=1
            while s[k]!='"':
                if s[k]=='\\': k+=1
                k+=1
        elif c=="'":
            k+=1
            while s[k]!="'":
                if s[k]=='\\': k+=1
                k+=1
        elif c=='`':
            k+=1
            while s[k]!='`': k+=1
        k+=1
    return k
def tr(s):
    out=[];i=0
    while True:
        m=call.search(s,i)
        if not m: out.append(s[i:]); return ''.join(out)
        j=m.end(); out.append(s[i:j])
        if s[max(0,m.start()-5):m.start()]=='func ':
            i=j; continue
        k=argend(s,j)
        arg=tr(s[j:k]); a=arg.strip()
        if a in('this_',''): new=arg
        elif re.fullmatch(r'rt\.Val\((\w+)\)',a): new='&'+re.fullmatch(r'rt\.Val\((\w+)\)',a)[1]
        elif re.fullmatch(r'\w+',a): new='&'+a
        else: new='rt.Ptr('+arg+')'
        out.append(new); i=k
open(p,'w').write(tr(s))
s=open(p).read()
s=re.sub(r'\bCases\(this_,', 'Cases(*this_,', s)
open(p,'w').write(s)
