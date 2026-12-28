"""Monta o tema próprio: python3 -I tema.py <pasta file.zip extraída> <pasta com inter-*.woff e geist-mono-*.woff> <saida>"""
import json,sys,os,copy,math,zipfile,functools,colorsys
import numpy as np
from PIL import Image,ImageDraw,ImageFont,ImageFilter
SRC,FONTES,OUT=sys.argv[1:4]
IMG=OUT+'/img';os.makedirs(IMG,exist_ok=True)
S=4
BG=(0,0,0);PAPEL=(255,255,255);FRACO=(152,152,157);TRILHO=(44,44,46);CARTAO=(28,28,30)
ROSA=(255,55,95);AZUL=(10,132,255);CIANO=(100,210,255);AMARELO=(255,214,10);LARANJA=(255,159,10);VERDE=(48,209,88);ROXO=(191,90,242)
PRE='/project/67004c7703ad6966e4fe0d13/resources/'
d=json.load(open(SRC+'/data.json'))
# as três últimas páginas do projeto são do sistema e o compilador as ignora
for p in copy.deepcopy([d['pageList'][7],*d['pageList'][7:]]): p.pop('$$hashKey',None);p['id']=str(len(d['pageList']));d['pageList'].append(p)
usados={}
@functools.cache
def fonte(t,fam='inter',peso=600): return ImageFont.truetype(f"{FONTES}/{fam}-latin-{peso}-normal.woff",t)
def novo(w,h,c=(0,0,0,0)): return Image.new('RGBA',(w*S,h*S),c)
def salva(im,nome,red=True):
    if red: im=im.resize((im.width//S,im.height//S),Image.LANCZOS)
    im.save(f'{IMG}/{nome}.png');usados[nome]=im;return nome
def esc(dr,x,y,t,tam,cor,anc='ls',peso=600): dr.text((x*S,y*S),t,font=fonte(tam*S,peso=peso),fill=cor,anchor=anc)

# ---- fontes: mesma grade do compilador (índice = código-1; faixa extra a partir de 127)
FX={'Portuguese':[*range(0xA1,0x100),*range(0x2010,0x2028),*range(0x2030,0x205F)],'weather':[0xB0]}
AV={}
def atlas(tam,faixa,fam):
    # O texto da tela tem largura fixa por letra: Geist Mono nos nomes, Inter nos números.
    pad=round(tam*.15)+(1 if tam in(20,22,24) else 0);W=tam+2*pad;num=fam=='inter'
    n=127+len(FX[faixa]);col=12 if faixa=='weather' else 18
    lado=col*W
    while (lado//W)*(lado//W)<n: lado+=W
    col=lado//W
    m=Image.new('L',(lado,lado),0)
    f=fonte(tam,fam);av=round(max(f.getlength(c) for c in '0123456789')*.95 if num else f.getlength('0')-(tam==13))
    for i,c in [(c-1,c) for c in range(33,127)]+[(127+k,c) for k,c in enumerate(FX[faixa])]:
        if c==0xAD: continue
        g=Image.new('L',(W,W),0);ff=f;larg=f.getlength(chr(c))
        dx=0
        if num and c==37: ff=fonte(round(tam*.78),fam)
        if num and c==0xB0: dx=-tam*.13
        if num and c==47: dx=-tam*.07
        ImageDraw.Draw(g).text((round(W/2+dx),round(W/2+tam*.36)),chr(c),font=ff,fill=255,anchor='ms')
        m.paste(g,((i%col)*W,(i//col)*W))
    im=Image.new('RGBA',(lado,lado),(0,0,0,0));im.putalpha(m);familia='Numeros' if num else 'Nomes';nome=f'{familia}-{tam}-bold-null-full-{faixa}'
    im.save(f'{IMG}/{nome}.png');AV[tam,faixa]=(nome,W,pad,av,col,m,familia)
for a in ((13,'Portuguese','geist-mono'),(14,'Portuguese','geist-mono'),(16,'Portuguese','geist-mono'),(20,'Portuguese','geist-mono'),(13,'weather','inter'),(15,'weather','inter'),(17,'weather','inter'),(24,'weather','inter')): atlas(*a)

# ---- tags
base=next(t for t in d['tagList'] if t.get('indexOfRegister')==1150);bstr=next(t for t in d['tagList'] if t.get('indexOfRegister')==1082)
def tag(nome,reg,txt=0):
    if any(t.get('indexOfRegister')==reg for t in d['tagList']): raise SystemExit(f'registrador repetido {reg}')
    t=copy.deepcopy(bstr if txt else base);t.pop('_indexOfRegister',None)
    t.update(name=nome,showName={'zh':nome,'en':nome},indexOfRegister=reg)
    if txt: t['stringNum']=txt
    d['tagList'].append(t);return nome
tag('CPU_Nivel',1080);tag('GPU_Nivel',1081);tag('RAM_Nivel',2012);tag('Bat_Nivel',2013)
tag('CPU_Txt',2020,16);tag('GPU_Txt',2021,16);tag('RAM_Txt',2022,16)
tag('Musica_1',1100,48);tag('Musica_2',1103,48);tag('Artista',1104,48);tag('Musica_Barra',1102);tag('Musica_Toca',2003)
for i in range(4): tag(f'Hora_{i+1}',2014+i)
tag('Data_Txt',2018,40);tag('Data_Sem',1333,32);tag('Data_Dia',1334,16);tag('Data_Mes',1335,32);tag('Hora_Txt',1336,16);tag('Musica_Tempo',1337,32);tag('Bat_Carga',1338);tag('Bat_Raio',1339)
BARRAS=[1086,1087,1088,1089,1091,1092,1093,1094,1095,1096,1097,1098,1099,1105,1106,1107]
for i,n in enumerate(BARRAS): tag(f'Barrinha_{i+1}',n)
tag('CPU_Temp',1108,16);tag('GPU_Temp',1109,16)
CAPA=range(1500,1581)
for i,n in enumerate(CAPA): tag(f'Capa_{i+1}',n)
for i in range(3):
    for k,s in enumerate(('1','2','Artista')): tag(f'Fila_{i+1}_{s}',1300+3*i+k,48)
for i in range(3): tag(f'Nome_{i+1}',1310+i,48)
tag('Nome_Artista',1313,48)
for i in range(3): tag(f'Grau_{i+1}',1320+i)
tag('Aviso',1330);tag('Musica_Pos',1331,16);tag('Musica_Dur',1332,16)
for i in range(7): tag(f'Linha_{i+1}',1340+i,64);tag(f'Apoio_{i+1}',1347+i,64)
for i in range(4): tag(f'Extenso_{i+1}',1354+i,48)
tag('Cabeca',1358)
for i in range(4): tag(f'Conta_{i+1}',1360+i)
tag('Conta_Txt',1364,48);tag('Imagem',1370)
for i in range(60): tag(f'Traco_{i+1}',1400+i)
tag('Cal_Titulo',1365,48)
for i in range(42): tag(f'Dia_{i+1}',1600+i);tag(f'Hoje_{i+1}',1650+i)

# ---- peças
def walk():
    for p in d['pageList']:
        for c in p.get('canvasList',[]):
            for s in c['subCanvasList']: yield from s['widgetList']
MT=copy.deepcopy(next(w for w in walk() if w['name']=='City'));MS=copy.deepcopy(next(w for w in walk() if w['name']=='Weather1_condition'))
SL=copy.deepcopy(d['pageList'][4]['canvasList'][0])
prev={}   # amostra para a prévia
def base_w(w,nome,tg,x,y,L,A,n):
    w['name']=nome;w['tag']=tg;w['zIndex']=n;w.pop('$$hashKey',None)
    w['info'].update(width=L,height=A,left=x,top=y,absoluteLeft=x,absoluteTop=y);return w
def texto(tg,x,y,L,A,tam,faixa,cor,alinha='center'):
    def f(n):
        w=base_w(copy.deepcopy(MT),tg+f'_{n}',tg,x,y,L,A,n);nome,W,pad,av,_,_,familia=AV[tam,faixa]
        w['info'].update(text=' ',fontFamily=familia,fontSize=tam,fontColor='rgba(%d,%d,%d,1)'%cor,fontRange=faixa,align=alinha,spacing=av-W,halfSpacing=av-tam,enableSpacing=False)
        w['info'].pop('matte',None);w.pop('matte',None)
        w['originFont'].update(src='\\'+nome+'.png',w=tam,h=tam,paddingX=pad,paddingY=pad,W=W,H=W,fontRange=faixa)
        cx=f'vazio-{L}-{A}'
        if cx not in usados: salva(Image.new('RGBA',(L,A),(0,0,0,0)),cx,False)
        s=w['texList'][0]['slices'][0];s['imgSrc']=s['originSrc']=PRE+cx+'.png'
        w['_p']=('t',tg,x,y,L,A,tam,faixa,cor,alinha);return w
    return f
def figura(tg,x,y,imgs,tam=None):
    L,A=tam or usados[imgs[0]].size
    def f(n):
        w=base_w(copy.deepcopy(MS),tg+f'_{n}',tg,x,y,L,A,n);m=w['texList'][0]['slices'][0];w['texList'][0]['slices']=[]
        for i in imgs:
            s=copy.deepcopy(m);s.update(imgName=i,imgSrc=PRE+i+'.png',originSrc=PRE+i+'.png',id=i+'.png',onlyColor=False);w['texList'][0]['slices'].append(s)
        w['_p']=('f',tg,x,y,imgs,tam);return w
    return f
def pagina(i,nome,fundo,itens):
    p=d['pageList'][i];fundo=fundo.convert('RGB');bg=salva(fundo.convert('RGBA'),f'fundo-{i}' if fundo.getbbox() else 'fundo-preto');p['_bg']=bg
    p.update(name=nome,backgroundImage=PRE+bg+'.png',originBackgroundImage=PRE+bg+'.png',backgroundColor='rgb(12,15,22)',actions=[],originActions=[],linkedAllWidgets=[])
    c=copy.deepcopy(SL);c.update(id=f'{i}.0',name=nome,refID=str(20+i),zIndex=1);d['refIDs'].append(str(20+i))
    s=c['subCanvasList'][0];s['id']=f'{i}.0.0';s['name']=nome;s['widgetList']=[]
    for n,f in enumerate(itens):
        w=f(n);w['id']=f'{i}.0.0.{n}';s['widgetList'].append(w)
    p['canvasList']=[c]
def fundo(titulo,topo=BG,base=BG):
    im=novo(240,240,BG+(255,));dr=ImageDraw.Draw(im)
    if topo!=base:
        for y in range(240*S): dr.line([0,y,240*S,y],fill=tuple(round(a+(b-a)*y/(240*S)) for a,b in zip(topo,base)))
    if titulo: esc(dr,14,28,titulo,18,PAPEL,peso=700)
    return im,dr
def mistura(a,b,t): return tuple(round(x+(y-x)*t) for x,y in zip(a,b))
def barras(pref,c1,c2,L,A,n=21,trilho=TRILHO+(255,)):
    r=[]
    for k in range(n):
        im=novo(L,A);dr=ImageDraw.Draw(im);dr.rounded_rectangle([0,0,L*S-1,A*S-1],A*S/2,fill=trilho)
        w=(L-A)*k/(n-1)+A
        if k:
            m=Image.new('L',im.size,0);ImageDraw.Draw(m).rounded_rectangle([0,0,w*S-1,A*S-1],A*S/2,fill=255)
            g=novo(L,A);gd=ImageDraw.Draw(g)
            for x in range(L*S): gd.line([x,0,x,A*S],fill=mistura(c1,c2,x/(L*S))+(255,))
            im.paste(g,(0,0),m)
        r.append(salva(im,f'{pref}-{k}'))
    return r
def anel(pref,c1,c2,D=104,n=21):
    r=[]
    for k in range(n):
        im=novo(D,D);dr=ImageDraw.Draw(im);G=10*S;a0,tot=135,270;R=(D-10)*S/2-G/2
        def arco(t,cor):
            N=max(1,int(180*t))
            for q in range(N+1):
                u=t*q/N;a=math.radians(a0+tot*u);X,Y=D*S/2+R*math.cos(a),D*S/2+R*math.sin(a);dr.ellipse([X-G/2,Y-G/2,X+G/2,Y+G/2],fill=cor(u)+(255,))
        arco(1,lambda u:TRILHO)
        if k: arco(k/(n-1),lambda u:mistura(c1,c2,u))
        r.append(salva(im,f'{pref}-{k}'))
    return r

# ---- aviso pequeno ao lado da hora: bateria fraca (1) ou processador quente (2)
avisos=[salva(novo(20,20),'aviso-0')]
b=novo(20,20);q=ImageDraw.Draw(b);q.rounded_rectangle([1*S,5*S,16*S,15*S],3*S,outline=ROSA+(255,),width=int(1.6*S));q.rounded_rectangle([17*S,8*S,18.6*S,12*S],.8*S,fill=ROSA+(255,));q.rounded_rectangle([3.4*S,7.4*S,6.6*S,12.6*S],S,fill=ROSA+(255,));avisos.append(salva(b,'aviso-1'))
b=novo(20,20);q=ImageDraw.Draw(b);lar=LARANJA+(255,);q.ellipse([5.5*S,10.5*S,13.5*S,18.5*S],fill=lar);q.rounded_rectangle([7*S,1.5*S,12*S,15*S],2.5*S,fill=lar);q.rounded_rectangle([8.8*S,4*S,10.2*S,14*S],.7*S,fill=(0,0,0,255));q.ellipse([7.7*S,12.7*S,11.3*S,16.3*S],fill=(0,0,0,255))
for y in(4,7.5,11): q.rounded_rectangle([14*S,y*S,17.5*S,(y+1.5)*S],.7*S,fill=lar)
avisos.append(salva(b,'aviso-2'))
AVI=lambda x=96,y=12: figura('Aviso',x,y,avisos)

# ---- 1 Sistema
im,dr=fundo('Sistema')
esc(dr,64,139,'CPU',14,ROSA,'ms',700);esc(dr,176,139,'GPU',14,CIANO,'ms',700)
esc(dr,14,167,'Memória',14,FRACO,peso=500);esc(dr,14,209,'Bateria',14,FRACO,peso=500)
REL=texto('dateHour',112,10,122,24,17,'weather',FRACO)
b=novo(16,16);ImageDraw.Draw(b).polygon([(x*S,y*S) for x,y in((9.6,.8),(3,9.2),(7.4,9.2),(6.2,15.2),(13,6.6),(8.6,6.6))],fill=VERDE+(255,))
texto_raio=figura('Bat_Raio',68,196,[salva(novo(16,16),'raio-0'),salva(b,'raio-1')])
pagina(0,'Sistema',im,[REL,AVI(),figura('CPU_Nivel',12,40,anel('cpu',ROSA,(255,120,150))),figura('GPU_Nivel',124,40,anel('gpu',AZUL,CIANO)),
  texto('CPU_Temp',34,62,60,20,15,'weather',FRACO),texto('GPU_Temp',146,62,60,20,15,'weather',FRACO),
  texto('CPU_Txt',22,80,84,32,24,'weather',PAPEL),texto('GPU_Txt',134,80,84,32,24,'weather',PAPEL),
  texto('RAM_Txt',182,152,48,20,15,'weather',PAPEL),figura('RAM_Nivel',14,176,barras('ram',LARANJA,AMARELO,212,10)),
  texto('Battery_Percent',182,194,48,20,15,'weather',PAPEL),texto_raio,figura('Bat_Carga',14,218,barras('carga',(28,92,46),(44,120,62),212,10)),figura('Bat_Nivel',14,218,barras('bat',VERDE,(120,230,140),212,10,21,(0,0,0,0)))])

# ---- 2 Música: a capa desfocada é uma malha de 9x9 cores de uma paleta fixa. Cada ponto
# pinta os quatro quadrados à sua volta; na ordem de leitura, as transparências
# empilhadas dão a interpolação bilinear exata.
PAL=json.load(open(os.path.dirname(os.path.abspath(__file__))+'/paleta5.json'));N=9;T=240//(N-1)
yy,xx=np.mgrid[0:T,0:T];xx=(xx+.5)/T;yy=(yy+.5)/T
PONTO=np.block([[xx*yy,(1-xx)*yy/(1-xx*yy)],[xx,np.ones((T,T))]])
def lado(i): return 0 if i==0 else 2 if i==N-1 else 1
capa={}
for v in range(3):
    for h in range(3):
        a=PONTO[T*(v==0):2*T-T*(v==2),T*(h==0):2*T-T*(h==2)];capa[v,h]=[]
        for k,c in enumerate(PAL):
            z=np.zeros(a.shape+(4,),'uint8');z[...,:3]=c;z[...,3]=np.round(a*255);capa[v,h].append(salva(Image.fromarray(z),f'capa{v}{h}-{k}',False))
malha=[figura(f'Capa_{j*N+i+1}',max(0,i*T-T),max(0,j*T-T),capa[lado(j),lado(i)]) for j in range(N) for i in range(N)]
# Cores de destaque: 16 vivas, 8 claras e branco.
TONS=[tuple(round(c*255) for c in colorsys.hsv_to_rgb(h/16,.68,1)) for h in range(16)]+[tuple(round(c*255) for c in colorsys.hsv_to_rgb(h/8,.32,1)) for h in range(8)]+[(255,255,255)]
mini=[]
for g,c in enumerate(TONS):
    for k in range(13):
        b=novo(6,60);h=6+54*k/12;ImageDraw.Draw(b).rounded_rectangle([0,(30-h/2)*S,6*S-1,(30+h/2)*S-1],3*S,fill=c+(255,));mini.append(salva(b,f'mini{g}-{k}'))
im,dr=fundo('')
rot=novo(100,28);esc(ImageDraw.Draw(rot),14,22,'Música',18,PAPEL,peso=700);salva(rot,'rotulo')
# título e aviso em uma figura só: a página tem de caber na memória da tela
rotulos=[]
for k in range(3):
    b=novo(108,32);b.alpha_composite(rot);b.alpha_composite(usados[f'aviso-{k}'] if usados[f'aviso-{k}'].width==20*S else usados[f'aviso-{k}'].resize((20*S,20*S)),(88*S,6*S));rotulos.append(salva(b,f'rotulo-{k}'))
toca=[]   # as duas barras da pausa viram, em 8 passos, as duas metades do triângulo
for k in range(8):
    b=novo(44,44);q=ImageDraw.Draw(b);q.ellipse([0,0,44*S-1,44*S-1],fill=(255,255,255,56));u=k/7;u=u*u*(3-2*u)
    for a,z in (([(14.5,13),(20,13),(20,31),(14.5,31)],[(17,13),(24.5,17.5),(24.5,26.5),(17,31)]),([(24,13),(29.5,13),(29.5,31),(24,31)],[(24.4,17.44),(32,22),(32,22),(24.4,26.56)])):
        q.polygon([(round((x0+(x1-x0)*u)*S),round((y0+(y1-y0)*u)*S)) for (x0,y0),(x1,y1) in zip(a,z)],fill=PAPEL+(255,))
    toca.append(salva(b,f'toca-{k}'))
CLARO=(225,225,230)
pagina(1,'Musica',im,malha+[figura('Aviso',0,6,rotulos),texto('dateHour',112,10,122,24,17,'weather',CLARO),figura('Musica_Toca',14,54,toca)]+
  [figura(f'Barrinha_{i+1}',70+i*10,46,mini) for i in range(16)]+[texto('Musica_1',2,112,236,28,20,'Portuguese',PAPEL),texto('Musica_2',2,138,236,28,20,'Portuguese',PAPEL),
  texto('Artista',2,170,236,22,14,'Portuguese',CLARO),figura('Musica_Barra',14,206,barras('mus',PAPEL,PAPEL,212,6,41,(255,255,255,70))),texto('Musica_Pos',14,216,50,18,13,'weather',CLARO,'left'),texto('Musica_Dur',182,216,50,18,13,'weather',CLARO)])

# ---- 5 Música com a fila: entra sozinha no lugar da 2 quando o app sabe as próximas
im,dr=fundo('')
rot=novo(104,176);q=ImageDraw.Draw(rot);q.rectangle([0,4*S,S,176*S],fill=(255,255,255,60));esc(q,8,14,'A seguir',13,CLARO,peso=700);salva(rot,'rotulo-fila')
pagina(4,'MusicaFila',im,malha+[figura('Aviso',0,6,rotulos),texto('dateHour',112,10,122,24,17,'weather',CLARO),
  figura('Musica_Toca',14,46,toca)]+[figura(f'Barrinha_{2*i+2}',66+i*9,38,mini) for i in range(7)]+
  [texto(f'Nome_{i+1}',14,106+21*i,118,22,16,'Portuguese',PAPEL,'left') for i in range(3)]+[texto('Nome_Artista',14,174,118,20,14,'Portuguese',CLARO,'left'),
  figura('Musica_Barra',14,206,barras('musf',PAPEL,PAPEL,114,6,41,(255,255,255,70))),texto('Musica_Tempo',14,216,114,18,13,'Portuguese',CLARO,'left'),figura('Musica_Toca',134,44,['rotulo-fila']*8)]+
  [texto(f'Fila_{i+1}_{s}',142,63+54*i+15*k,96,17,13,'Portuguese',PAPEL if k<2 else (190,190,198),'left') for i in range(3) for k,s in enumerate(('1','2','Artista'))])

# ---- ícones do clima
def icone(k,L):
    im=novo(L,L);q=ImageDraw.Draw(im);u=L*S/100
    def sol(x,y,r,c=AMARELO):
        for a in range(0,360,45):
            z=math.radians(a);q.line([x*u+math.cos(z)*(r+7)*u,y*u+math.sin(z)*(r+7)*u,x*u+math.cos(z)*(r+16)*u,y*u+math.sin(z)*(r+16)*u],fill=c+(255,),width=int(6*u))
        q.ellipse([(x-r)*u,(y-r)*u,(x+r)*u,(y+r)*u],fill=c+(255,))
    def lua(x,y,r):
        m=Image.new('L',im.size,0);z=ImageDraw.Draw(m);z.ellipse([(x-r)*u,(y-r)*u,(x+r)*u,(y+r)*u],fill=255);z.ellipse([(x-r*.35)*u,(y-r*1.25)*u,(x+r*1.45)*u,(y+r*.55)*u],fill=0)
        im.paste((226,220,255,255),(0,0),m)
    def nuvem(y=0,c=(240,243,250)):
        for e in((14,50,50,86),(30,32,70,72),(54,46,90,86)): q.ellipse([e[0]*u,(e[1]+y)*u,e[2]*u,(e[3]+y)*u],fill=c+(255,))
        q.rectangle([32*u,(60+y)*u,72*u,(86+y)*u],fill=c+(255,))
    if k==0: sol(50,50,24)
    if k==1: sol(64,34,17);nuvem()
    if k==2: nuvem(-6)
    if k==3:
        nuvem(-20)
        for x in(30,50,70): q.line([x*u,74*u,(x-7)*u,92*u],fill=CIANO+(255,),width=int(6*u))
    if k==4: lua(50,50,32)
    if k==5: lua(62,34,24);nuvem()
    if k==6:
        nuvem(-20)
        for x,y in((28,80),(50,88),(72,80)): q.ellipse([(x-5)*u,(y-5)*u,(x+5)*u,(y+5)*u],fill=PAPEL+(255,))
    return im
for L in(88,48,36):
    for k in range(8): salva(icone(k,L),f'clima{L}-{k}')
ic=lambda L:[f'clima{L}-{k}' for k in range(8)]

# ---- relógios: 3 empilhado, 6 com anel de segundos, 7 em cartões (o por extenso usa a página 8)
def digitos(pref,L,A,tam,cor,cartao=None,alto=.36,peso=700):
    r=[]
    for k in range(10):
        z=novo(L,A)
        if cartao: ImageDraw.Draw(z).rounded_rectangle([0,0,L*S-1,A*S-1],10*S,fill=cartao+(255,))
        ImageDraw.Draw(z).text((L*S/2,(A/2+tam*alto)*S),str(k),font=fonte(tam*S,peso=peso),fill=cor+(255,),anchor='ms')
        if cartao: ImageDraw.Draw(z).rectangle([0,(A/2-1)*S,L*S,(A/2+1)*S],fill=(0,0,0,255))
        r.append(salva(z,f'{pref}-{k}'))
    return r
im,dr=fundo('')
gh=digitos('gh',76,100,122,PAPEL);gm=digitos('gm',76,100,122,ROSA)
pagina(2,'Relogio',im,[figura('Hora_1',4,14,gh),figura('Hora_2',78,14,gh),figura('Hora_3',4,126,gm),figura('Hora_4',78,126,gm),
  AVI(210,10),texto('Data_Sem',160,34,78,24,16,'Portuguese',FRACO),texto('Data_Dia',160,58,78,32,24,'weather',PAPEL),texto('Data_Mes',160,88,78,24,16,'Portuguese',FRACO),
  figura('Weather_1_Type',175,136,[f'clima48-{k}' for k in range(8)]),texto('currentTemp',160,188,78,32,24,'weather',PAPEL)])

def traco(a,cor):
    # cada traço do anel é uma figura de 16x16 girada, com o centro a 108 px do meio da tela
    b=novo(16,16);q=ImageDraw.Draw(b);z=math.radians(a-90);c,s=math.cos(z)*S,math.sin(z)*S
    p=[(8*S+c*r,8*S+s*r) for r in(-5,5)];q.line(p,fill=cor,width=int(3.4*S))
    for x,y in p: q.ellipse([x-1.7*S,y-1.7*S,x+1.7*S,y+1.7*S],fill=cor)
    return b
anel60=[]
for i in range(60):
    z=math.radians(i*6-90);x,y=round(120+108*math.cos(z)-8),round(120+108*math.sin(z)-8)
    anel60.append(figura(f'Traco_{i+1}',x,y,[salva(traco(i*6,c+(255,)),f'traco{i}-{k}') for k,c in enumerate((TRILHO,ROSA,LARANJA))]))
med=digitos('med',36,60,58,PAPEL)
def pontos(im,cy,d=8,v=11):
    for y in(cy-v,cy+v): ImageDraw.Draw(im).ellipse([(120-d/2)*S,(y-d/2)*S,(120+d/2)*S,(y+d/2)*S],fill=PAPEL)
im,dr=fundo('');pontos(im,120)
quatro=lambda n,y:[figura(f'{n}_{i+1}',x,y,med) for i,x in enumerate((36,73,131,168))]
pagina(5,'RelogioAnel',im,anel60+quatro('Hora',90)+[texto('Data_Txt',30,60,180,22,14,'Portuguese',ROSA),AVI(110,34),figura('Weather_1_Type',72,158,ic(36)),texto('currentTemp',108,160,64,32,24,'weather',PAPEL)])

im,dr=fundo('');pontos(im,112)
car=digitos('car',50,92,74,PAPEL,(36,36,40))
pagina(6,'RelogioCartoes',im,[figura(f'Hora_{i+1}',x,66,car) for i,x in enumerate((4,58,132,186))]+[texto('Data_Txt',2,24,236,28,20,'Portuguese',PAPEL),AVI(110,4),
  figura('Weather_1_Type',66,180,ic(36)),texto('currentTemp',106,182,76,32,24,'weather',PAPEL)])

# ---- 8 Texto: lembretes, agenda, mensagens, computador ou a hora por extenso
cab=[]
for k,(s,c) in enumerate((('',PAPEL),('Lembretes',AMARELO),('Agenda',ROSA),('Mensagens',VERDE),('Rede e disco',CIANO))):
    b=novo(116,40)
    if s: esc(ImageDraw.Draw(b),14,28,s,18 if k<4 else 15,c,peso=700)
    cab.append(salva(b,f'cabeca-{k}'))
im,dr=fundo('')
CINZA=(152,152,157)
pagina(7,'Texto',im,[figura('Cabeca',0,0,cab),texto('Hora_Txt',170,10,64,24,17,'weather',FRACO)]+
  [texto(f'{n}_{i+1}',12,42+27*i,222,26,16,'Portuguese',c,'left') for i in range(7) for n,c in(('Linha',PAPEL),('Apoio',CINZA))]+
  [texto(f'Extenso_{i+1}',0,62+32*i,240,30,20,'Portuguese',PAPEL if i<3 else ROSA) for i in range(4)])

# ---- 9 Cronômetro
im,dr=fundo('');pontos(im,120)
pagina(8,'Cronometro',im,anel60+quatro('Conta',90)+[texto('Conta_Txt',30,58,180,22,14,'Portuguese',LARANJA),AVI(110,34)])

# ---- 10 Imagens: o app troca só os pixels destas figuras; 160 na memória, 240 na tela
NIMG=int(os.environ.get('NIMG','13'));fig=[]
for k in range(NIMG):
    b=Image.new('RGBA',(160,160),(k*3+4,k*5%60,40,255));ImageDraw.Draw(b).text((80,80),f'{k+1}',font=fonte(40),fill=PAPEL+(255,),anchor='mm')
    fig.append(salva(b,f'imagem-{k}',False))
im,dr=fundo('');pagina(9,'Imagens',im,[figura('Imagem',0,0,fig,(240,240))])

# ---- 11 Calendário: 0 é vazio, 1 a 31 os dias de semana e 32 a 62 os mesmos em cinza
num=[salva(novo(24,16),'dia-0')]
for c in(PAPEL,FRACO):
    for k in range(1,32):
        b=novo(24,16);esc(ImageDraw.Draw(b),12,13.4,str(k),15,c,'ms');num.append(salva(b,f'dia-{len(num)}'))
b=novo(28,28);ImageDraw.Draw(b).ellipse([0,0,28*S-1,28*S-1],fill=ROSA+(255,));hoje=[salva(novo(28,28),'hoje-0'),salva(b,'hoje-1')]
b=novo(212,16)
for i,s in enumerate('DSTQQSS'): esc(ImageDraw.Draw(b),16+30*i,12.5,s,12,FRACO if i in(0,6) else (199,199,204),'ms',700)
sem=salva(b,'semana');im,dr=fundo('')
pagina(10,'Calendario',im,[texto('Cal_Titulo',14,10,140,24,16,'Portuguese',ROSA,'left'),AVI(152,12),texto('Hora_Txt',170,10,64,24,17,'weather',FRACO),figura('Hoje_1',14,42,[sem,sem])]+
  [figura(f'Hoje_{i+1}',16+30*(i%7),64+28*(i//7),hoje) for i in range(42)]+[figura(f'Dia_{i+1}',18+30*(i%7),70+28*(i//7),num) for i in range(42)])

# ---- 4 Clima: a temperatura grande usa uma figura por algarismo (10 é vazio, 11 é menos)
grau=[]
for k,s in enumerate([*'0123456789','','−']):
    b=Image.new('L',(32*S,56*S),0);ImageDraw.Draw(b).text((16*S,47*S),s,font=fonte(52*S,peso=600),fill=255,anchor='ms')
    z=Image.new('RGBA',b.size,PAPEL+(0,));z.putalpha(b);grau.append(salva(z,f'grau-{k}'))
im,dr=fundo('Clima',(38,98,178),(12,34,84))
v=novo(240,240)
for x in(14,125): ImageDraw.Draw(v).rounded_rectangle([x*S,140*S,(x+101)*S,230*S],18*S,fill=(255,255,255,34))
ImageDraw.Draw(im).ellipse([197*S,82*S,208*S,93*S],outline=PAPEL,width=round(3.6*S))
im.alpha_composite(v);AZ=(196,216,245)
pagina(3,'Clima',im,[AVI(),texto('dateHour',112,10,122,24,17,'weather',AZ),figura('Weather_1_Type',14,42,ic(88)),texto('city',104,46,132,24,14,'Portuguese',AZ),figura('Grau_1',96,70,grau),figura('Grau_2',128,70,grau),figura('Grau_3',160,70,grau),
  figura('Weather_2_Type',40,142,ic(48)),texto('Weather_2_Temp_Desc',16,188,97,18,14,'Portuguese',AZ),texto('forecastTemp1',16,206,97,20,15,'weather',PAPEL),
  figura('Weather_3_Type',151,142,ic(48)),texto('Weather_3_Temp_Desc',127,188,97,18,14,'Portuguese',AZ),texto('forecastTemp2',127,206,97,20,15,'weather',PAPEL)])

# ---- prévia, com uma capa inventada
from PIL import ImageFilter
ex=Image.new('RGB',(240,240),(250,120,40));q=ImageDraw.Draw(ex);q.ellipse((80,40,230,200),fill=(255,220,90));q.rectangle((0,170,240,240),fill=(150,20,90));ex=ex.filter(ImageFilter.GaussianBlur(9))
def perto(c): return min(range(len(PAL)),key=lambda k:sum((a-(b/255)**1.05*127)**2 for a,b in zip(PAL[k],c)))
EX_CAPA=[perto(ex.getpixel((min(239,i*T),min(239,j*T)))) for j in range(N) for i in range(N)];EX_TOM=1
V=dict(dateHour='24/12 17:42',CPU_Nivel=5,GPU_Nivel=9,CPU_Txt='23%',GPU_Txt='47%',RAM_Nivel=13,RAM_Txt='65%',Bat_Nivel=16,Battery_Percent='82%',
 Musica_1='Nome da música',Musica_2='em duas linhas',Artista='Nome do artista',Musica_Barra=17,Musica_Toca=0,Hora_1=1,Hora_2=7,Hora_3=4,Hora_4=2,
 Data_Txt='Quinta, 24 dez',**{f'Barrinha_{i+1}':EX_TOM*13+v for i,v in enumerate([4,7,10,8,12,9,11,6,8,10,5,7,9,4,6,3])},CPU_Temp='52°',GPU_Temp='47°',**{f'Capa_{i+1}':v for i,v in enumerate(EX_CAPA)},Weather_1_Type=1,currentTemp='26°',city='São Paulo',Weather_2_Type=0,Weather_3_Type=3,Weather_2_Temp_Desc='Sex 25',Weather_3_Temp_Desc='Sáb 26',forecastTemp1='38°',forecastTemp2='29°',Grau_1=10,Grau_2=2,Grau_3=6,Nome_1=' ',Nome_2='Nome da',Nome_3='música',Nome_Artista='Artista',Aviso=0,Musica_Pos='1:20',Musica_Tempo='1:20 de 3:45',Musica_Dur='3:45',Data_Sem='Quinta',Hora_Txt='17:42',Data_Dia='24',Data_Mes='dez',Cabeca=1,Bat_Carga=18,Bat_Raio=1,Conta_1=2,Conta_2=4,Conta_3=3,Conta_4=8,Conta_Txt='Foco',Imagem=0,Cal_Titulo='Dezembro 2026',**{f'Hoje_{i+1}':int(i==25) for i in range(42)},**{f'Dia_{i+1}':(lambda n:0 if n<1 or n>31 else n+31*(i%7 in(0,6)))(i-1) for i in range(42)},**{f'Traco_{i+1}':int(i<38) for i in range(60)},**{f'Linha_{i+1}':s for i,s in enumerate(['Comprar ração','Ligar para o dentista','às 15h',' ','Live às 20h',' ',' '])},**{f'Apoio_{i+1}':' ' for i in range(7)},**{f'Extenso_{i+1}':' ' for i in range(4)},
 **{f'Fila_{i+1}_{s}':v for i,l in enumerate([('Próxima','música','Primeiro nome'),('Outra canção','da fila','Segundo nome'),('Curta',' ','Terceiro nome')]) for s,v in zip(('1','2','Artista'),l)})
tel=[]
for i in range(11):
    t=usados[d['pageList'][i].pop('_bg')].copy()
    for w in d['pageList'][i]['canvasList'][0]['subCanvasList'][0]['widgetList']:
        p=w.pop('_p')
        if p[0]=='f': f=usados[p[4][V[p[1]]]];t.alpha_composite(f.resize(p[5],Image.BICUBIC) if p[5] else f,(p[2],p[3]));continue
        _,tg,x,y,L,A,tam,fx,cor,al=p;nome,W,pad,av,col,m,_=AV[tam,fx];s=V[tg];X=x+(0 if al=='left' else (L-av*len(s))/2)+av/2
        if av*len(s)>L: print('ESTOURA',tg,av*len(s),L)
        for ch in s:
            c=ord(ch);k=c-1 if c<128 else 127+FX[fx].index(c)
            if ch!=' ':
                g=m.crop(((k%col)*W,(k//col)*W,(k%col+1)*W,(k//col+1)*W));z=Image.new('RGBA',(W,W),cor+(0,));z.putalpha(g);t.alpha_composite(z,(round(X-W/2),max(0,round(y+A/2-W/2))))
            X+=av
    tel.append(t)
g=28;fol=Image.new('RGB',(5*480+6*g,3*480+4*g),(226,228,233))
for i,t in enumerate(tel):
    t.convert('RGB').save(f'{OUT}/tela-{i+1}.png')
    fol.paste(t.convert('RGB').resize((480,480),Image.LANCZOS),(g+(i%5)*(480+g),g+(i//5)*(480+g)))
fol.save(OUT+'/previa.png')
for p in d['pageList']: p.pop('_bg',None)
json.dump(d,open(IMG+'/data.json','w'),ensure_ascii=False)
z=zipfile.ZipFile(OUT+'/tema.zip','w',zipfile.ZIP_DEFLATED)
for f in sorted(os.listdir(IMG)): z.write(f'{IMG}/{f}',f)
z.close();print('ok',len(os.listdir(IMG)))
