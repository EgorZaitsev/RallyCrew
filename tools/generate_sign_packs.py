"""Rebuild three original alternatives to RallyCrew's base HUD pictograms.

All contours derive from local geometric primitives. No game textures or
publisher logos are used. Run after generate_signs.py to update the previews.
"""
import argparse
import math
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFilter, ImageFont

import generate_signs as art


PACKS=("wrc","dirt","rbr")
LABELS=("RallyCrew","WRC","DiRT","RBR")
PALETTES={
    "wrc":("#FF676B","#FFCB55","#8FE4AD","#84DFFF","#F4F7F9"),
    "dirt":("#FF835A","#FFC856","#C0DF67","#8ED7DA","#FFF1D1"),
    "rbr":("#F69479","#F0C284","#AFD6AA","#ADD2DD","#F5E9CE"),
}
BASE_COLORS=(art.RED,art.AMBER,art.GREEN,art.BLUE,art.PAPER)


def tint(color,pack):
    return PALETTES[pack][BASE_COLORS.index(color)] if color in BASE_COLORS else color


def rgb(color):
    return tuple(bytes.fromhex(color.lstrip("#")))


def direction_sign(pack,side,n,font):
    s=art.Sign()
    severity=tint((art.RED,art.AMBER,art.GREEN)[(n-1)//2],pack)
    if pack=="wrc":
        # A broad technical route. The stem, circular arc and tangent form a
        # single run, with a white tracer at the start of the approach.
        a=math.radians((145,118,92,68,46,26)[n-1])
        r=(16,18,21,28,37,48)[n-1]
        start=(88,64)
        path=[(88,103)]+[(start[0]-r*(1-math.cos(a*t/40)),start[1]-r*math.sin(a*t/40)) for t in range(41)]
        x,y=path[-1]
        path.append((x-30*math.sin(a),y-30*math.cos(a)))
        s.arrow(art.mirror(path,side),severity,13,22)
        s.line(art.mirror([(88,101),(88,89)],side),art.PAPER,3)
        x=32 if side=="left" else 96
        s.text(x,93,str(n),43,art.PAPER,font)
    elif pack=="dirt":
        # A broad bent chevron with a forward leaning stem. Both bend and
        # apex change with severity, unlike the circular WRC route.
        corners=(
            [(93,102),(88,57),(75,36),(60,35),(36,72)],
            [(92,102),(86,53),(70,35),(31,51)],
            [(91,102),(84,55),(69,42),(25,42)],
            [(89,103),(84,67),(74,48),(42,28)],
            [(88,103),(82,64),(73,43),(52,21)],
            [(87,103),(82,65),(74,40),(64,19)],
        )
        s.arrow(art.mirror(corners[n-1],side),severity,14,24)
        s.line(art.mirror([(99,100),(95,85)],side),art.PAPER,3)
        s.text(33 if side=="left" else 94,94,str(n),49,art.PAPER,font)
    else:
        # Open arrowheads and a slender route resemble a handwritten roadbook.
        a=math.radians((145,114,89,61,39,22)[n-1])
        r=(21,23,26,34,41,49)[n-1]
        path=[(85,101)]+[(85-r*(1-math.cos(a*t/40)),69-r*math.sin(a*t/40)) for t in range(41)]
        x,y=path[-1]
        tip=(x-25*math.sin(a),y-25*math.cos(a))
        path.append(tip)
        s.line(art.mirror(path,side),severity,8)
        tangent=(-math.sin(a),-math.cos(a))
        bx,by=tip[0]-18*tangent[0],tip[1]-18*tangent[1]
        head=[(bx-10*tangent[1],by+10*tangent[0]),tip,(bx+10*tangent[1],by-10*tangent[0])]
        s.line(art.mirror(head,side),severity,7)
        x=35 if side=="left" else 93
        s.line(art.arc_points(x,94,17,0,360),severity,2.4)
        s.text(x,92,str(n),31,art.PAPER,font)
    return s.finish()


def trim_image(im,pack):
    # Affine transforms apply to the geometry itself. Premultiplied resizing
    # keeps colour out of transparent pixels around the contours.
    if pack=="dirt":
        return im.transform(im.size,Image.Transform.AFFINE,(1.04,0.12,-20,0,1.04,-5),
                            resample=Image.Resampling.BICUBIC)
    side=242 if pack=="wrc" else 234
    canvas=Image.new("RGBA",im.size)
    canvas.alpha_composite(im.resize((side,side),Image.Resampling.LANCZOS),
                           ((256-side)//2,(256-side)//2))
    return canvas


def material(im,pack):
    im=trim_image(im,pack)
    alpha=im.getchannel("A")
    if pack=="dirt":
        # Add ink outside the contour, leaving the interior details untouched.
        extra=ImageChops.subtract(alpha.filter(ImageFilter.MaxFilter(5)),alpha)
        thick=Image.new("RGBA",im.size,tint(art.PAPER,pack))
        thick.putalpha(extra.point(lambda a:a*0.63))
        thick.alpha_composite(im)
        return thick
    if pack=="rbr":
        # A strong enclosing pen line with a light watercolour wash inside
        # larger blobs makes the same boulder, crest or bridge legible at 36 px.
        inside=alpha.filter(ImageFilter.MinFilter(9))
        im.putalpha(ImageChops.subtract(alpha,inside.point(lambda a:a*0.55)))
        return im
    # WRC's cut-metal profile has a narrow high-contrast highlight only on
    # the upper exposed edges, retaining the pictogram's local colour coding.
    lower=Image.new("L",im.size)
    lower.paste(alpha,(0,3))
    shine=ImageChops.subtract(alpha,lower).point(lambda a:a*0.62)
    highlight=Image.new("RGBA",im.size,"#EDF7F5")
    highlight.putalpha(shine)
    im.alpha_composite(highlight)
    return im


def rim(pack,name,im):
    category=art.outline_color(name)
    if not category:
        return im
    ink=rgb(tint(category,pack))
    border=Image.new("RGBA",(512,512))
    d=ImageDraw.Draw(border)
    def line(points,width,alpha=220):
        d.line([(x*4,y*4) for x,y in points],fill=(*ink,alpha),width=width*4,joint="curve")
    if pack=="wrc":
        line([(14,4),(123,4),(123,111),(111,123),(4,123),(4,14),(14,4)],2)
        line([(4,37),(4,14),(14,4),(34,4)],4)
    elif pack=="dirt":
        # Three open rally stripes carry the severity without boxing the icon.
        line([(6,42),(13,12),(44,12)],4)
        line([(81,116),(113,116),(121,86)],4)
        line([(16,105),(12,115)],3)
        line([(25,105),(21,115)],3)
    else:
        d.rounded_rectangle((17,17,495,495),radius=98,outline=(*ink,150),width=6)
        line([(50,124),(78,124)],3)
    im.alpha_composite(border.resize(im.size,Image.Resampling.LANCZOS))
    return im


def new_no_cut(pack):
    s=art.Sign()
    red=tint(art.RED,pack)
    if pack=="wrc":
        # A legal path round a corner and a barred shortcut over the apex.
        s.line([(26,100),(26,60),(34,44),(51,33),(104,33)],art.PAPER,7)
        s.line([(48,103),(48,68),(54,59),(65,55),(104,55)],art.MUTED,5)
        s.line([(49,92),(90,53)],red,8)
        s.line([(55,56),(83,86)],red,8)
    elif pack=="dirt":
        # Keep recognisable scissors in an angular prohibitory octagon.
        for x in (45,83):
            s.line(art.arc_points(x,84,11,0,360),art.PAPER,7)
        s.line([(48,74),(88,32)],art.PAPER,7)
        s.line([(80,74),(41,32)],art.PAPER,7)
        s.line([(40,9),(88,9),(118,39),(118,89),(89,118),(39,118),(9,88),(9,40),(40,9)],red,5)
        s.line([(26,25),(101,100)],art.BACK,13)
        s.line([(26,25),(101,100)],red,7)
    else:
        s.line(art.arc_points(64,64,52,0,360),red,4)
        s.line([(32,89),(32,64),(39,46),(50,40),(93,40)],art.PAPER,6)
        for x,y in [(47,85),(58,74),(69,63),(79,53)]:
            s.dot(x,y,3.8,art.PAPER)
        s.line([(27,26),(100,101)],art.BACK,12)
        s.line([(27,26),(100,101)],red,7)
    return s.finish()


def variant(name,glyph,pack,font):
    direction,_,grade=name.partition("-")
    if direction in ("left","right") and grade.isdigit():
        return rim(pack,name,direction_sign(pack,direction,int(grade),font))
    if name=="no-cut":
        return new_no_cut(pack)
    return rim(pack,name,material(glyph.finish(),pack))


def paste(sheet,icon,x,y,side):
    plot=icon.resize((side,side),Image.Resampling.LANCZOS)
    sheet.paste(plot,(x,y),plot)


def previews(root,packs,fontpath):
    root.mkdir(exist_ok=True,parents=True)
    def font(n):
        return ImageFont.truetype(str(fontpath),n)
    bg="#191D19"
    fg=art.PAPER
    small="#B6BBB1"
    sheet=Image.new("RGB",(1220,390),bg)
    d=ImageDraw.Draw(sheet)
    d.text((25,19),"Rosebank Farm  ·  2067 м",font=font(29),fill=fg)
    d.text((25,62),"Левый 3, не резать, очень длинный, раскрывается до 6",font=font(21),fill=small)
    for i,(label,icons) in enumerate(zip(LABELS,packs)):
        x=24+i*300
        d.text((x+4,119),label,font=font(22),fill=fg)
        d.line((x+4,155,x+276,155),fill="#546056",width=1)
        paste(sheet,icons["left-3"],x,177,142)
        for j,key in enumerate(("no-cut","very-long","opens")):
            px=x+144+j*45
            paste(sheet,icons[key],px,229,44)
            if key=="opens":
                d.rounded_rectangle((px+11,278,px+33,299),radius=6,fill="#363D36")
                d.text((px+22,288),"6",font=font(14),fill=fg,anchor="mm")
    d.text((25,347),"Авторские пиктограммы RallyCrew",font=font(16),fill=small)
    sheet.save(root/"sign-packs.png")
    samples=(("no-cut","Не резать"),("cut","Срезать"),("short","Короткий"),("long","Длинный"),
             ("very-long","Очень длинный"),("tightens","Сужается"),("opens","Раскрывается"))
    sheet=Image.new("RGB",(910,235),bg)
    d=ImageDraw.Draw(sheet)
    d.text((18,10),"Уточнения RallyCrew",font=font(23),fill=fg)
    for i,(key,label) in enumerate(samples):
        x=10+i*128
        paste(sheet,packs[0][key],x+27,51,70)
        paste(sheet,packs[0][key],x+44,140,36)
        d.text((x+62,194),label,font=font(14),fill=fg,anchor="mt")
    sheet.save(root/"sign-details.png")


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--font",type=Path,default=Path("C:/Windows/Fonts/segoeuib.ttf"))
    parser.add_argument("--preview-dir",type=Path)
    args=parser.parse_args()
    glyphs=art.masters(args.font)
    collection=[]
    if args.preview_dir:
        collection.append({name:Image.open(art.OUTPUT/f"{name}.png").convert("RGBA") for name in glyphs})
    for pack,face in zip(PACKS,("bahnschrift.ttf","impact.ttf","consolab.ttf")):
        folder=art.OUTPUT/pack
        folder.mkdir(parents=True,exist_ok=True)
        fontpath=args.font.parent/face
        if not fontpath.is_file():
            fontpath=args.font
        tiles={}
        for name,glyph in glyphs.items():
            im=variant(name,glyph,pack,fontpath)
            im.save(folder/f"{name}.png",optimize=True)
            if args.preview_dir:
                tiles[name]=im
        collection.append(tiles)
    if args.preview_dir:
        previews(args.preview_dir,collection,args.font)


if __name__=="__main__":
    main()
