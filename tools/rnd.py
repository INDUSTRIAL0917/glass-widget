import numpy as np,cv2,functools
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.basePen import decomposeQuadraticSegment
import sys
P=sys.argv[1] if len(sys.argv)>1 else 'PretendardVariable.ttf'
@functools.lru_cache
def font(wg):
    from fontTools.ttLib.removeOverlaps import removeOverlaps
    t=instancer.instantiateVariableFont(TTFont(P),{'wght':wg}); cm=t.getBestCmap()
    removeOverlaps(t,[cm[ord(c)] for c in '0123456789']); return t
def flat(t,ch):
    gs=t.getGlyphSet(); pen=DecomposingRecordingPen(gs); g=gs[t.getBestCmap()[ord(ch)]]; g.draw(pen); out=[]
    for op,a in pen.value:
        if op=='moveTo': c=[np.array(a[0],float)]; brk=[0]
        elif op=='lineTo':
            p=np.array(a[0],float); n=max(2,int(np.hypot(*(p-c[-1]))/6)); s=c[-1]
            c+=[s+(p-s)*i/n for i in range(1,n+1)]; brk.append(len(c)-1)
        elif op=='qCurveTo':
            for q,p in decomposeQuadraticSegment(a):
                s=c[-1]; q=np.array(q,float); p=np.array(p,float); n=24
                c+=[(1-u)**2*s+2*u*(1-u)*q+u*u*p for u in np.linspace(0,1,n+1)[1:]]; brk.append(len(c)-1)
        elif op=='closePath':
            if np.hypot(*(c[0]-c[-1]))<1e-6: c.pop(); brk=[b%len(c) for b in brk]
            else:
                s=c[-1];p=c[0];n=max(2,int(np.hypot(*(p-s))/6)); c+=[s+(p-s)*i/n for i in range(1,n)]
            out.append((np.array(c),sorted(set(brk))))
    return out,g.width
def area(A): return .5*np.sum(A[:,0]*np.roll(A[:,1],-1)-A[:,1]*np.roll(A[:,0],-1))
def rounded(t,ch,r):
    cs,w=flat(t,ch); sg=np.sign(area(max(cs,key=lambda c:abs(area(c[0])))[0])); res=[]
    for A,brk in cs:
        n=len(A); D=np.hypot(*(np.roll(A,-1,0)-A).T); S=np.r_[0,np.cumsum(D)]; T=S[-1]
        at=lambda s:np.array([np.interp(s%T,S,np.r_[A[:,k],A[:1,k]]) for k in(0,1)])
        cor=[]
        for i in brk:
            u=A[i]-A[i-1]; v=A[(i+1)%n]-A[i]; a=np.degrees(np.arctan2(u[0]*v[1]-u[1]*v[0],u@v))*sg
            if a>24: cor.append((i,a))
        if not cor: res.append(A); continue
        L=[]
        for j,(i,a) in enumerate(cor):
            gp=(S[i]-S[cor[j-1][0]])%T or T; gn=(S[cor[(j+1)%len(cor)][0]]-S[i])%T or T
            L.append(min(r*np.tan(np.radians(min(a,125))/2),.497*gp,.497*gn))
        out=[]
        for j,(i,a) in enumerate(cor):
            p0,p3,c=at(S[i]-L[j]),at(S[i]+L[j]),A[i]
            k=4/3*np.tan(np.radians(a)/4)/np.tan(np.radians(a)/2)
            p1=p0+(c-p0)*k; p2=p3+(c-p3)*k
            for u in np.linspace(0,1,25): out.append((1-u)**3*p0+3*u*(1-u)**2*p1+3*u*u*(1-u)*p2+u**3*p3)
            e=S[i]+L[j]; nx=cor[(j+1)%len(cor)][0]; f=S[nx]-L[(j+1)%len(cor)]
            while f<e-1e-6: f+=T
            for s in np.arange(e+3,f-1,3): out.append(at(s))
        res.append(np.array(out))
    return res,w
def digit(ch,size=236,wg=660,r=15,q=6):
    t=font(wg); em=t['head'].unitsPerEm; s=size*q/em
    cs,w=rounded(t,ch,r*em/size); W=int(w*size/em)+40; m=np.zeros((220*q,W*q),np.uint8)
    cv2.fillPoly(m,[np.round(np.c_[20*q+c[:,0]*s,194*q-c[:,1]*s]*16).astype(np.int32) for c in cs],255,cv2.LINE_AA,4)
    return cv2.resize(m,(W,220),interpolation=cv2.INTER_AREA),w*size/em
