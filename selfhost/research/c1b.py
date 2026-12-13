p='selfhost/syntax/parse.kg'
s=open(p).read()
for a,b in [('val keywords: List<String> = listOf(','val keywords: Set<String> = setOf('),
            ('val assignOps: List<String> = listOf(','val assignOps: Set<String> = setOf(')]:
    assert a in s; s=s.replace(a,b)
open(p,'w').write(s)
