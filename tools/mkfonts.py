# usage: python mkfonts.py PretendardVariable.ttf   (needs fonttools, skia-pathops, numpy, opencv-python)
import sys,json,os
A=os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','assets')
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer
from fontTools import subset
import rnd
P=rnd.P
def tnum(t):
    m={}
    g=t['GSUB'].table
    for fr in g.FeatureList.FeatureRecord:
        if fr.FeatureTag=='tnum':
            for i in fr.Feature.LookupListIndex:
                for st in g.LookupList.Lookup[i].SubTable:
                    st=getattr(st,'ExtSubTable',st)
                    if hasattr(st,'mapping'): m.update(st.mapping)
    for c in t['cmap'].tables:
        for k in range(48,58):
            if k in c.cmap and c.cmap[k] in m: c.cmap[k]=m[c.cmap[k]]
    return len(m)
for w in (450,500,550,600,650,700):
    t=instancer.instantiateVariableFont(TTFont(P),{'wght':w}); n=tnum(t)
    o=subset.Options(); o.layout_features=[]; o.hinting=False; o.notdef_outline=True; o.name_IDs=[0,13,14]; o.drop_tables+=['GSUB','GPOS','GDEF','STAT','vhea','vmtx']
    s=subset.Subsetter(o)
    s.populate(unicodes=list(t.getBestCmap()) if w==500 else [*range(32,127),0xB0,0x2013,0xB7]); s.subset(t)
    fn=f'{A}/p{w}.ttf'; t.save(fn)
    import os; print(w,n,len(t.getBestCmap()),os.path.getsize(fn),t['hhea'].ascent,t['hhea'].descent,t['head'].unitsPerEm)
f=rnd.font(680); em=f['head'].unitsPerEm; d={}
for ch in '0123456789':
    cs,w=rnd.rounded(f,ch,18*em/236); d[ch]=dict(adv=w/em,c=[[[round(x/em,5),round(y/em,5)] for x,y in c] for c in cs])
json.dump(d,open(A+'/digits.json','w'),separators=(',',':'))
