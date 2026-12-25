import sys
from PIL import Image, ImageDraw
out, items = sys.argv[1], sys.argv[2:]
ims=[]
for it in items:
    lab, path = it.split('=',1)
    im=Image.open(path).convert('RGB'); h=900
    if im.height!=h: im=im.resize((int(im.width*h/im.height),h))
    if im.width>700: im=im.resize((700,int(h*700/im.width)))
    c=Image.new('RGB',(im.width,im.height+30),'white'); c.paste(im,(0,30)); ImageDraw.Draw(c).text((8,8),lab,fill='black'); ims.append(c)
W=sum(i.width for i in ims)+10*(len(ims)-1); H=max(i.height for i in ims)
s=Image.new('RGB',(W,H),'white'); x=0
for i in ims: s.paste(i,(x,0)); x+=i.width+10
s.save(out)
