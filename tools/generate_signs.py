"""Render RallyCrew's transparent 256 px HUD pictograms with Pillow."""

import argparse
import math
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont, ImageFilter, ImageChops


ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "internal/webui/static/signs"
SCALE = 8
SIZE = 128
PNG_SIZE = 256
PAPER = "#FFF3D9"
GREEN = "#ADE09A"
AMBER = "#FAC367"
RED = "#FF7962"
BLUE = "#8CD8F1"
MUTED = "#7F918A"
BACK = (0,0,0,0)


def interpolate(a,b,t):
    return (a[0]+(b[0]-a[0])*t,a[1]+(b[1]-a[1])*t)


def rounded_path(points,radius,closed=False):
    """Round vertices locally with tangent-continuous quadratic Béziers."""
    path=[]
    for pt in points:
        if not path or math.dist(pt,path[-1])>1e-6:
            path.append(pt)
    if closed and len(path)>1 and math.dist(path[0],path[-1])<1e-6:
        path.pop()
    if len(path)<3:
        return path
    result=[] if closed else [path[0]]
    for j in range(0 if closed else 1,len(path) if closed else len(path)-1):
        a,b,c=path[j-1],path[j],path[(j+1)%len(path)]
        left,right=math.dist(a,b),math.dist(b,c)
        trim=min(radius,left*0.4,right*0.4)
        p=interpolate(b,a,trim/left)
        q=interpolate(b,c,trim/right)
        result.append(p)
        for i in range(1,7):
            t=i/6
            result.append(interpolate(interpolate(p,b,t),interpolate(b,q,t),t))
    if not closed:
        result.append(path[-1])
    return result


class Sign:
    def __init__(self):
        self.image = Image.new("RGBA", (SIZE * SCALE, SIZE * SCALE))
        self.draw = ImageDraw.Draw(self.image)

    def points(self, points):
        return [(round(x*SCALE), round(y*SCALE)) for x, y in points]

    def dot(self, x, y, radius, color):
        self.draw.ellipse(self.points([(x-radius,y-radius), (x+radius,y+radius)]), fill=color)

    def line(self, points, color, width=8):
        # Build a continuous ribbon around the curve. Integer-quantized joins
        # in ImageDraw.line can leave seams on high-curvature, wide strokes.
        closed=len(points)>2 and math.dist(points[0],points[-1])<0.001
        path=rounded_path(points,width*0.8,closed)
        if closed:
            path.append(path[0])
        half=width/2
        for (x,y),(ex,ey) in zip(path,path[1:]):
            angle=math.atan2(ey-y,ex-x)
            nx,ny=-math.sin(angle)*half,math.cos(angle)*half
            self.draw.polygon(self.points([(x+nx,y+ny),(ex+nx,ey+ny),
                                           (ex-nx,ey-ny),(x-nx,y-ny)]),fill=color)
            self.dot(x,y,half,color)
        self.dot(*path[-1],half,color)

    def polygon(self, points, color):
        self.draw.polygon(self.points(rounded_path(points,1.3,True)), fill=color)

    def arrow(self, points, color, width=10, head=21):
        # The shaft and softly filleted head meet perpendicular to the final
        # tangent. Saturated colour is continuous through both shoulders.
        x,y = points[-1]
        px,py = points[-2]
        angle = math.atan2(y-py, x-px)
        dx,dy = math.cos(angle),math.sin(angle)
        bx,by = x-head*dx, y-head*dy
        path=list(points)
        while len(path)>1 and (x-path[-1][0])*dx+(y-path[-1][1])*dy < head:
            path.pop()
        self.line(path+[(bx+dx,by+dy)],color,width)
        def local(forward,side):
            return (bx+forward*dx-side*dy,by+forward*dy+side*dx)
        profile=[local(-3,-width/2),local(0,-width/2),local(-0.4,-head*0.63),
                 (x,y),local(-0.4,head*0.63),local(0,width/2),local(-3,width/2)]
        self.draw.polygon(self.points(rounded_path(profile,2.4,True)),fill=color)

    def text(self, x, y, value, size, color, bold_font):
        f = ImageFont.truetype(str(bold_font), size*SCALE)
        self.draw.text((x*SCALE, y*SCALE),value,font=f,anchor="mm",fill=color)

    def finish(self):
        return self.image.resize((PNG_SIZE,PNG_SIZE), Image.Resampling.LANCZOS)


def mirror(points, direction):
    return [(128-x if direction=="right" else x,y) for x,y in points]


def turn(direction, grade, bold_font):
    sign = Sign()
    angle = [142,112,89,65,43,23][grade-1]
    radius = [19,22,25,31,43,57][grade-1]
    sx, sy = 87, 67
    points = [(sx,105)]
    for i in range(25):
        a = math.radians(angle*i/24)
        points.append((sx-radius*(1-math.cos(a)), sy-radius*math.sin(a)))
    a = math.radians(angle)
    x,y = points[-1]
    length = 33 if grade<4 else 29
    points.append((x-length*math.sin(a), y-length*math.cos(a)))
    color = [RED,RED,AMBER,AMBER,GREEN,GREEN][grade-1]
    sign.arrow(mirror(points,direction),color,11,21)
    sign.text(34 if direction=="left" else 94,96,str(grade),45,PAPER,bold_font)
    return sign


def bent(direction, kind):
    sign=Sign()
    if kind=="hairpin":
        points=[(87,104),(87,52)]
        for i in range(25):
            angle=math.pi*i/24
            points.append((64+23*math.cos(angle),52-23*math.sin(angle)))
        points.append((41,93))
        color=RED
    elif kind=="square":
        points=[(88,103),(88,44),(23,44)]
        color=AMBER
    elif kind=="keep":
        sign.line(mirror([(43,98),(43,38),(53,18)],direction),MUTED,5)
        sign.line(mirror([(100,98),(100,38),(110,18)],direction),MUTED,5)
        points=[(83,100),(83,80),(61,56),(61,23)]
        color=BLUE
    else:
        points=[(78,105),(78,78),(75,60),(60,19)]
        color=GREEN
    sign.arrow(mirror(points,direction),color)
    return sign


def wave(x0,x1,y,amplitude,cycles):
    return [(x,y+amplitude*math.sin((x-x0)/(x1-x0)*math.tau*cycles)) for x in range(x0,x1+1)]


def terrain_crest(size="normal"):
    """Use the actual hill profile to distinguish relief, including at 32 px."""
    s=Sign()
    amplitude={"small":21,"normal":40,"big":64,"long":32,"double":34}[size]
    profile=[]
    for x in range(13,116):
        t=(x-13)/102
        if size=="double":
            height=math.sin(2*math.pi*t)**2
        elif size=="long":
            height=1-math.cos(math.pi*t)**6
        else:
            height=math.sin(math.pi*t)**2
        profile.append((x,91-amplitude*height))
    s.polygon(profile+[(115,101),(13,101)],"#345763")
    s.line(profile,BLUE,8)
    if size=="long":
        s.line([(23,96),(105,96)],BLUE,3)
    return s


def terrain_jump(size="normal"):
    s=Sign()
    rise={"small":15,"normal":28,"big":47,"double":22}[size]
    ramps=[(14,32,55),(69,84,108)] if size=="double" else [(14,46,109)]
    for start,lip,land in ramps:
        takeoff=[(start,95),(start+(lip-start)*0.43,91),(lip,79)]
        s.polygon(takeoff+[(lip,101),(start,101)],"#345763")
        s.line(takeoff,BLUE,7)
        # A parabolic flight path with distinctly different apex heights. The
        # starting ramp, landing and open air separate a jump from a crest.
        path=[]
        for i in range(33):
            t=i/32
            path.append((lip-6+t*(land-lip+5),72-rise*4*t*(1-t)))
        s.arrow(path,PAPER,5 if size=="double" else 6,12 if size=="double" else 16)
        s.line([(land-9,94),(land+2,91)],BLUE,6)
    return s


def symbol(name):
    s=Sign()
    if name=="straight":
        s.arrow([(64,103),(64,19)],GREEN,12,24)
    elif name=="crest":
        return terrain_crest()
    elif name=="dip":
        profile=[(16,87),(28,84),(39,75),(51,56),(59,48),(67,45),(77,47),(86,55),(99,74),(112,80)]
        profile=[(x,130-y) for x,y in profile]
        s.polygon(profile+[(112,101),(16,101)],"#345763")
        s.line(profile,BLUE)
    elif name=="jump":
        return terrain_jump()
    elif name=="bumps":
        s.line(wave(15,113,70,-12,2.5),BLUE)
        s.line([(20,99),(108,99)],MUTED,4)
    elif name=="bridge":
        s.line([(14,62),(114,62)],BLUE,9)
        for x in (29,99): s.line([(x,39),(x,93)],PAPER,6)
        s.line([(30,42),(43,54),(62,59),(83,54),(98,42)],BLUE,5)
        s.line(wave(18,110,102,3,3),BLUE,4)
    elif name in ("start","finish"):
        s.line([(30,105),(30,24)],PAPER,7)
        if name=="start": s.polygon([(35,25),(93,43),(35,61)],GREEN)
        else:
            for row in range(3):
                for col in range(4):
                    x,y=35+col*15,25+row*14
                    s.polygon([(x,y),(x+15,y),(x+15,y+14),(x,y+14)],PAPER if (row+col)%2==0 else "#425047")
    elif name=="distance":
        # Leave the centre clear for the live distance number.
        s.line([(21,86),(21,97),(107,97),(107,86)],BLUE,5)
        for x in (43,64,85):
            s.line([(x,92),(x,97)],BLUE,3)
    elif name in ("cut","no-cut"):
        # Open scissors have distinct finger holes, crossed blades and a pivot
        # even when this modifier is rendered at 36 px.
        ink=GREEN if name=="cut" else PAPER
        for x in (45,83):
            s.line(arc_points(x,88,11,0,360),ink,7)
        s.line([(51,78),(67,59)],ink,7)
        s.line([(77,78),(61,59)],ink,7)
        s.polygon([(58,62),(35,26),(35,40),(51,63),(58,69)],ink)
        s.polygon([(69,63),(94,26),(91,43),(74,66),(67,69)],ink)
        s.dot(64,61,6,ink)
        s.dot(64,61,2.2,BACK)
        if name=="no-cut":
            s.line(arc_points(64,64,54,0,360),RED,6)
            s.line([(26,26),(102,102)],BACK,12)
            s.line([(26,26),(102,102)],RED,7)
    elif name in ("caution","double-caution"):
        s.line([(64,18),(112,99),(16,99),(64,18)],RED,6)
        for x in ([64] if name=="caution" else [55,73]):
            s.line([(x,50),(x,70)],PAPER,7)
            s.dot(x,83,4.5,PAPER)
    elif name=="rocks":
        for p in [[(17,92),(24,68),(43,60),(58,77),(54,94)],[(53,94),(65,63),(86,54),(105,72),(111,94)],[(72,38),(80,25),(95,31),(94,42),(80,47)]]:
            s.polygon(p,RED)
        s.line([(68,74),(80,65)],BACK,4)
    elif name=="logs":
        for x,y in [(74,48),(76,78)]:
            s.polygon([(x-37,y+7),(x-2,y-14),(x+15,y-4),(x-22,y+20)],AMBER)
            s.dot(x-29,y+14,11,AMBER); s.dot(x-29,y+14,6,BACK); s.dot(x-29,y+14,2.5,AMBER)
    elif name in ("tightens","opens","narrows"):
        if name=="narrows":
            for d in ("left","right"):
                s.line(mirror([(29,102),(29,84),(47,51),(47,25)],d),AMBER,7)
            s.arrow([(64,93),(64,37)],PAPER,6,13)
        else:
            inward=name=="tightens"
            for d in ("left","right"):
                path=[(26,94),(28,77),(39,61),(54,43)] if inward else [(50,94),(48,74),(38,54),(22,32)]
                s.arrow(mirror(path,d),AMBER if inward else GREEN,8,17)
    elif name=="slow":
        for y,w in [(100,58),(85,48),(72,39)]: s.line([(64-w/2,y),(64+w/2,y)],AMBER,5)
        s.arrow([(64,23),(64,65)],AMBER,9,19)
    elif name=="water":
        s.polygon([(64,17),(80,40),(81,49),(76,57),(64,61),(53,58),(47,51),(47,42)],BLUE)
        for y in (78,95): s.line(wave(16,112,y,4,3),BLUE,5)
    elif name=="junction":
        s.line([(25,64),(103,64)],MUTED,12)
        s.arrow([(64,104),(64,19)],PAPER,12,22)
    elif name=="chicane":
        s.arrow([(45,104),(45,84),(78,60),(78,44),(57,26)],AMBER,10,19)
    else:
        raise ValueError(name)
    return s


def arc_points(cx,cy,radius,start,end):
    return [(cx+radius*math.cos(math.radians(start+(end-start)*i/28)),
             cy+radius*math.sin(math.radians(start+(end-start)*i/28))) for i in range(29)]


def eye(s,color):
    outline=[(17,64),(29,49),(45,39),(64,35),(83,39),(100,49),(112,64),
             (99,79),(82,89),(64,93),(45,89),(29,80),(17,64)]
    s.line(outline,color,6)
    s.dot(64,64,15,color)
    s.dot(64,64,7,BACK)


def road_surface(name):
    s=Sign()
    if name=="tarmac":
        s.polygon([(46,22),(82,22),(111,105),(17,105)],MUTED)
        s.line([(64,31),(64,45)],BACK,4)
        s.line([(64,63),(64,91)],BACK,6)
    elif name=="gravel":
        for x,y,r in [(31,39,7),(61,28,5),(88,44,9),(48,62,11),(22,83,5),(74,81,8),(100,85,5),(44,99,5),(88,103,4)]:
            s.polygon([(x-r,y),(x-r//2,y-r),(x+r//2,y-r),(x+r,y+r//2),(x,y+r)],AMBER)
    elif name=="cobble":
        for row in range(3):
            boundaries=[20,49,80,108] if row%2==0 else [20,35,65,95,108]
            for a,b in zip(boundaries,boundaries[1:]):
                y=27+row*25
                s.draw.rounded_rectangle(s.points([(a+2,y),(b-2,y+20)]),radius=4*SCALE,fill=MUTED)
    elif name=="snow":
        for i in range(6):
            angle=i*math.pi/3+math.pi/6
            dx,dy=math.cos(angle),math.sin(angle)
            s.line([(64,64),(64+43*dx,64+43*dy)],BLUE,6)
            for side in (-1,1):
                s.line([(64+26*dx,64+26*dy),(64+35*dx-side*10*dy,64+35*dy+side*10*dx)],BLUE,5)
    elif name=="ice":
        s.polygon([(16,83),(34,46),(95,30),(112,66),(85,94),(35,103)],BLUE)
        s.line([(78,37),(65,60),(73,66),(58,89)],BACK,4)
        s.line([(30,83),(60,83)],BACK,4)
    return s


def modifier(name):
    s=Sign()
    if name in ("long","very-long","short"):
        if name=="very-long":
            # A longer sweeping path traced by a second, smaller arc on the
            # inside. Neither span resembles a road-width dimension line.
            path=arc_points(64,82,45,165,334)
            s.line(arc_points(64,82,29,177,278),BLUE,5)
        elif name=="long":
            path=arc_points(64,93,45,199,341)
        else:
            path=arc_points(69,91,36,207,306)
        s.arrow(path,BLUE,8,17)
        s.dot(*path[0],5,BLUE)
    elif name in ("inside","outside"):
        # Two concentric road edges and a trajectory on the indicated side.
        for r in (26,80):
            s.line(arc_points(25,102,r,-90,0),MUTED,5)
        r=38 if name=="inside" else 68
        s.arrow(arc_points(25,102,r,-87,-5),AMBER,8,15)
    elif name=="middle":
        for x in (30,98):
            s.line([(x,100),(x,25)],MUTED,6)
        s.arrow([(64,100),(64,22)],BLUE)
    elif name in ("small","big"):
        top=67 if name=="small" else 26
        s.line([(35,100),(93,100)],MUTED,6)
        s.line([(49,top-6),(79,top-6)],MUTED,5)
        s.arrow([(64,91),(64,top)],BLUE,8,13)
    elif name=="double":
        for dx in (0,42):
            s.polygon([(16+dx,72),(40+dx,38),(59+dx,72),(40+dx,93)],BLUE)
    elif name=="widens":
        for d in ("left","right"):
            s.line(mirror([(43,99),(43,81),(25,48),(25,24)],d),GREEN,7)
        s.arrow([(64,97),(64,31)],PAPER,6,14)
    elif name in ("unknown","maybe"):
        if name=="maybe":
            s.line([(35,101),(35,66),(46,51)],MUTED,7)
            s.arrow([(35,67),(25,51),(23,34)],MUTED,6,14)
        ox=13 if name=="maybe" else 0
        q=[(43,48),(46,38),(53,31),(65,28),(76,31),(84,38),(85,48),(80,56),
           (69,64),(63,70),(63,77)]
        s.line([(x+ox,y) for x,y in q],AMBER if name=="maybe" else PAPER,9)
        s.dot(63+ox,95,6,AMBER if name=="maybe" else PAPER)
    elif name in ("continues","into","and","then"):
        if name=="continues":
            for x in (26,65):
                s.line([(x,37),(x,49)],MUTED,5)
                s.line([(x,81),(x,93)],MUTED,5)
            s.arrow([(17,65),(112,65)],BLUE,9,20)
        elif name=="into":
            s.line([(25,30),(25,58),(43,72),(75,72)],MUTED,8)
            s.arrow([(25,96),(92,47)],BLUE,10,20)
        elif name=="and":
            # Linked chain: both instructions belong together.
            for x,y in ((49,76),(79,49)):
                s.line(arc_points(x,y,21,0,360),BLUE,8)
            s.line([(53,74),(75,51)],PAPER,7)
        else:
            for dx in (0,38):
                s.line([(27+dx,36),(53+dx,64),(27+dx,92)],BLUE,10)
    elif name in ("hidden","deceptive"):
        eye(s,MUTED)
        if name=="hidden":
            s.line([(27,26),(101,100)],BACK,14)
            s.line([(27,26),(101,100)],RED,7)
        else:
            s.polygon([(74,18),(55,57),(70,57),(54,109),(90,56),(73,55),(85,18)],AMBER)
    elif name in ("early","late"):
        s.line([(19,89),(107,89)],MUTED,5)
        s.line([(64,79),(64,98)],MUTED,5)
        x=34 if name=="early" else 85
        s.line([(x,86),(x,32)],PAPER,6)
        s.polygon([(x+4,32),(x+31,43),(x+4,55)],AMBER)
    elif name in ("up","down"):
        s.polygon([(17,95),(109,54),(109,95)],"#416474")
        route=[(23,78),(104,40)]
        s.arrow(route if name=="up" else route[::-1],BLUE,9,19)
    elif name=="slippery":
        s.polygon([(54,24),(84,29),(80,56),(48,51)],RED)
        for x in (53,76):
            s.line([(x,60),(x-7,71),(x+3,84),(x-8,103)],BLUE,5)
    elif name=="tree":
        s.line([(64,85),(64,105)],AMBER,10)
        for y,w in ((77,39),(56,31),(38,21)):
            s.polygon([(64,y-24),(64+w,y+13),(64-w,y+13)],GREEN)
    elif name=="ditch":
        s.line([(15,53),(38,53),(55,89),(74,89),(91,53),(114,53)],RED,7)
        s.arrow([(65,19),(65,67)],PAPER,6,14)
    elif name=="gate":
        for x in (23,105):
            s.line([(x,31),(x,99)],AMBER,8)
        s.line([(30,46),(98,46),(98,80),(30,80),(30,46)],PAPER,5)
        s.line([(31,79),(96,47)],PAPER,5)
    elif name=="grid":
        s.line([(34,26),(18,100),(110,100),(94,26),(34,26)],AMBER,6)
        for y in (41,57,75,90):
            inset=(100-y)*0.20
            s.line([(23+inset,y),(105-inset,y)],MUTED,5)
    elif name=="bales":
        for x,y in [(17,68),(64,68),(41,38)]:
            s.draw.rounded_rectangle(s.points([(x,y),(x+46,y+30)]),radius=7*SCALE,fill=AMBER)
            for j in (12,34): s.line([(x+j,y+3),(x+j,y+27)],BACK,3)
    elif name=="tunnel":
        outer=[(19,100),(19,64)]+arc_points(64,64,45,180,360)+[(109,100)]
        inner=[(35,100),(35,64)]+arc_points(64,64,29,180,360)+[(93,100)]
        s.polygon(outer+inner[::-1],BLUE)
        for x in (52,76): s.line([(x,97),(61 if x<64 else 67,71)],MUTED,4)
    elif name=="camber":
        s.polygon([(17,99),(110,67),(110,99)],MUTED)
        s.polygon([(39,57),(61,40),(80,36),(94,51),(91,63),(45,79),(33,73)],BLUE)
        for x,y in ((46,75),(85,62)): s.dot(x,y,8,BACK);s.dot(x,y,4,PAPER)
    elif name=="kinks":
        s.arrow([(38,106),(47,85),(70,67),(54,53),(78,35),(84,18)],AMBER,8,16)
    elif name=="sudden":
        s.polygon([(68,17),(39,68),(61,66),(49,110),(92,52),(69,55),(85,17)],RED)
    elif name=="outtrack":
        s.line([(30,104),(40,22)],MUTED,5);s.line([(82,104),(72,22)],MUTED,5)
        s.arrow([(56,98),(57,73),(95,43)],RED,9,19)
    elif name=="stop":
        s.polygon([(44,18),(84,18),(110,44),(110,84),(84,110),(44,110),(18,84),(18,44)],RED)
        s.line([(41,64),(87,64)],PAPER,10)
    elif name=="flat":
        s.line(arc_points(64,81,39,170,369),GREEN,9)
        s.line([(64,81),(86,53)],PAPER,7)
        s.dot(64,81,8,PAPER)
    elif name=="turn":
        s.arrow([(64,104),(64,70),(58,56),(44,41),(28,36)],AMBER,8,17)
        s.arrow([(64,70),(69,57),(83,42),(101,36)],AMBER,8,17)
    elif name=="acute":
        s.arrow([(86,101),(76,26),(41,80)],RED,9,19)
    elif name=="hairpin":
        points=[(88,100),(88,52)]+arc_points(64,52,24,0,-180)+[(40,98)]
        s.line(points,RED,10)
        s.line([(26,98),(54,98)],PAPER,5)
        s.line([(75,98),(101,98)],PAPER,5)
    else:
        raise ValueError(name)
    return s


COMPOSITES = {
    "crest": ("small","big","long","double"),
    "jump": ("small","big","double","maybe"),
    "bridge": ("narrows",),
    "cut": ("small","big"),
    "rocks": ("inside","outside"),
    "logs": ("inside","outside"),
    "tree": ("inside","outside"),
    "ditch": ("outside",),
    "gate": ("narrows",),
    "grid": ("narrows",),
    "chicane": ("keep-left","keep-right"),
    "hairpin-left": ("opens","acute"),
    "hairpin-right": ("opens","acute"),
    "tightens": ("acute","sudden"),
    "opens": ("flat",),
    "very-long": ("big","double"),
}


def compound(base, qualifier):
    sign=Sign()
    def paste_art(source, origin, side):
        area=(12*SCALE,12*SCALE,116*SCALE,116*SCALE)
        art=source.image.crop(area).resize((side*SCALE,side*SCALE),Image.Resampling.LANCZOS)
        sign.image.alpha_composite(art,(origin[0]*SCALE,origin[1]*SCALE))
    paste_art(base,(8,6),91)
    # Separate the silhouettes with a small local knockout instead of a box
    # behind the qualifier. Empty space remains transparent over the game.
    badge=Sign()
    area=(12*SCALE,12*SCALE,116*SCALE,116*SCALE)
    glyph=qualifier.image.crop(area).resize((49*SCALE,49*SCALE),Image.Resampling.LANCZOS)
    badge.image.alpha_composite(glyph,(74*SCALE,74*SCALE))
    halo=badge.image.getchannel("A").filter(ImageFilter.MaxFilter(2*SCALE+1))
    sign.image.putalpha(ImageChops.subtract(sign.image.getchannel("A"),halo))
    sign.image.alpha_composite(badge.image)
    return sign


def outline_color(name):
    # Give directional, terrain and hazard signs one consistent rim. Neutral
    # modifiers remain unframed so they cannot compete with the main call.
    direction,sep,grade=name.partition("-")
    if direction in ("left","right") and sep and grade in "123456":
        return (RED,RED,AMBER,AMBER,GREEN,GREEN)[int(grade)-1]
    if name.startswith("hairpin") or name in ("acute","stop"):
        return RED
    if name.startswith(("square-","chicane")) or name in ("turn","kinks"):
        return AMBER
    if name.startswith("flat") or name in ("straight","start","finish"):
        return GREEN
    if name.startswith(("crest","jump","bridge")) or name in (
        "dip","bumps","water","up","down","camber","tarmac","gravel","cobble","snow","ice","tunnel"
    ):
        return BLUE
    if name.startswith(("rocks","logs","tree","ditch","gate","grid")) or name in (
        "caution","double-caution","slippery","deceptive","sudden","outtrack","bales","hidden"
    ):
        return RED
    if name.startswith("keep-") or name in ("middle","junction"):
        return BLUE
    return None


def frame(sign,color):
    # Apply once, after compositing the qualifier. For a small HUD icon the
    # narrow continuous rim survives downsampling without adding a solid tile.
    rgb=tuple(bytes.fromhex(color.lstrip("#")))
    sign.draw.rounded_rectangle(sign.points([(3,3),(125,125)]),radius=18*SCALE,
                                outline=(*rgb,207),width=round(2.8*SCALE))


def masters(font):
    icons={}
    for direction in ("left","right"):
        for grade in range(1,7):
            icons[f"{direction}-{grade}"]=turn(direction,grade,font)
    for kind in ("flat","hairpin","square","keep"):
        for direction in ("left","right"):
            icons[f"{kind}-{direction}"]=bent(direction,kind)
    for name in ("straight crest dip jump bumps bridge start finish distance no-cut cut caution double-caution "
                 "rocks logs tightens opens slow narrows water junction chicane").split():
        icons[name]=symbol(name)
    for name in ("unknown long very-long short inside outside middle small big double widens maybe continues "
                 "into and hidden early late down up slippery tree ditch gate grid bales tunnel camber deceptive "
                 "kinks sudden outtrack stop flat turn acute hairpin then").split():
        icons[name]=modifier(name)
    for name in ("tarmac","gravel","cobble","snow","ice"):
        icons[name]=road_surface(name)
    for base,badges in COMPOSITES.items():
        for badge in badges:
            if base=="crest":
                glyph=terrain_crest(badge)
            elif base=="jump" and badge in ("small","big","double"):
                glyph=terrain_jump(badge)
            else:
                glyph=compound(icons[base],icons[badge])
            icons[f"{base}-{badge}"]=glyph
    return icons


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--font",type=Path,default=Path("C:/Windows/Fonts/segoeuib.ttf"))
    parser.add_argument("--contact-sheet",type=Path)
    args=parser.parse_args()
    OUTPUT.mkdir(parents=True,exist_ok=True)
    icons=masters(args.font)
    for name,glyph in icons.items():
        color=outline_color(name)
        if color:
            frame(glyph,color)
    tiles={name:icon.finish() for name,icon in icons.items()}
    for name,tile in tiles.items():
        tile.save(OUTPUT/f"{name}.png",optimize=True)
    if args.contact_sheet:
        cell_width,cell_height,cols=137,150,7
        sheet=Image.new("RGB",(cell_width*cols,cell_height*math.ceil(len(tiles)/cols)),"#171916")
        draw=ImageDraw.Draw(sheet)
        font=ImageFont.truetype(str(args.font),14)
        for i,(name,tile) in enumerate(tiles.items()):
            x,y=i%cols*cell_width,i//cols*cell_height
            preview=tile.resize((128,128),Image.Resampling.LANCZOS)
            sheet.paste(preview,(x+4,y),preview)
            draw.text((x+cell_width//2,y+128),name,fill=PAPER,font=font,anchor="mt")
        sheet.save(args.contact_sheet)


if __name__=="__main__":
    main()
