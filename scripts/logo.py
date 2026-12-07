# Draws spacecat's logo as pixel art: a cat whose body is a page, trailing a rainbow.
W=H=24
g=[['.']*W for _ in range(H)]
def put(x,y,rows):
    for j,r in enumerate(rows):
        for i,c in enumerate(r):
            if c!=' ': g[y+j][x+i]=c
# rainbow, waving in two-column steps
for x in range(0,9):
    off=(x//2)%2
    for k,c in enumerate("ROYLBV"):
        g[8+k+off][x]=c
# tail
put(5,12,["KK  ","KGKK"," KGK","  KK"])
# feet
for x in (7,10,14,17): put(x,18,["KGK","KKK"])
# body: a page
put(7,6,[" KKKKKKKKKKK ",
         "KFFFFFFFFFFFK",
         "KFPPPPPPPFFFK",
         "KFFFFFFFFFFFK",
         "KFPPPPPPPPPFK",
         "KFFFFFFFFFFFK",
         "KFPPPPPPFFFFK",
         "KFFFFFFFFFFFK",
         "KFPPPPFFFFFFK",
         "KFFFFFFFFFFFK",
         "KFFFFFFFFFFFK",
         " KKKKKKKKKKK "])
# head
put(14,9,["KK     KK",
          "KGK   KGK",
          "KGGKKKGGK",
          "KGGGGGGGK",
          "KGKGGGKGK",
          "KGWGGGWGK"[:0] or "KGGGGGGGK",
          "KCGKGKGCK",
          "KGGGKGGGK"[:0] or " KGGGGGK ",
          "  KKKKK  "])
# stars
for x,y in [(3,3),(19,4),(21,21),(2,20)]:
    put(x-1,y-1,[" S ","S S"," S "])
for x,y in [(11,2),(22,8),(6,22),(14,22),(1,6)]: g[y][x]='S'
col=dict(K="#1c1b33",G="#a7adba",F="#fff4dc",P="#ff8fbe",C="#ff8fbe",S="#ffffff",
         R="#ff3b3b",O="#ff9f1a",Y="#ffe933",L="#3ddc5a",B="#2f9bff",V="#7a55ff")
import sys
CAT=len(sys.argv)>1
if CAT:
    for y in range(H):
        for x in range(W):
            if g[y][x] in 'ROYLBVS': g[y][x]='.'
out=['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" shape-rendering="crispEdges">',
     '<title>spacecat</title>']
if CAT: out[0]=out[0].replace('0 0 24 24','5 6 18 14')
else: out.append('<rect width="24" height="24" rx="5" fill="#0d2b5e"/>')
for c in col:
    d=""
    for y in range(H):
        x=0
        while x<W:
            if g[y][x]==c:
                n=1
                while x+n<W and g[y][x+n]==c: n+=1
                d+=f"M{x} {y}h{n}v1h-{n}z"; x+=n
            else: x+=1
    if d: out.append(f'<path fill="{col[c]}" d="{d}"/>')
out.append('</svg>')
open(__import__('os').path.dirname(__file__)+'/../web/'+('cat' if CAT else 'logo')+'.svg','w').write("\n".join(out)+"\n")
