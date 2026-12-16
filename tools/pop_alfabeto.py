#!/usr/bin/env python3
"""POP alfabeto — completely new style, no wobble.

Clean geometric vector look: saturated rotating backgrounds, giant
letter card, two new mascots (LUMA the magenta star teaches, PIPO
the cyan ball repeats), confetti shapes, bounce-in animation.
Reuses the Piper audio + SRT timing from the Mazi-style render;
only the pictures are new. 1920x1080, 24fps, subtitles burned in.
"""
import math, re, subprocess, sys
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent.parent
WAV = ROOT / "examples/output/alfabeto.wav"
SRT = ROOT / "examples/output/alfabeto.srt"
OUT = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / "examples/output/alfabeto-pop.mp4"
W, H, FPS = 1920, 1080, 24
BOLD = "/usr/share/fonts/truetype/noto/NotoSansDisplay-Bold.ttf"
BLACK = "/usr/share/fonts/truetype/noto/NotoSansDisplay-Black.ttf"
import os
if not os.path.exists(BLACK):
    BLACK = BOLD

# Popping palette: (bg, card, letter, accent)
PALETTES = [
    ("#FF2E88", "#FFF200", "#1A1AFF", "#00E5FF"),
    ("#00C853", "#FFFFFF", "#FF2E88", "#FFF200"),
    ("#1A1AFF", "#FF6D00", "#FFFFFF", "#FFF200"),
    ("#FF6D00", "#00E5FF", "#1A1AFF", "#FFFFFF"),
    ("#AA00FF", "#00FF87", "#1A0033", "#FF2E88"),
    ("#00B0FF", "#FF2E88", "#FFFFFF", "#FFF200"),
    ("#FFD600", "#1A1AFF", "#FFFFFF", "#FF2E88"),
    ("#00E5A0", "#FF2E88", "#FFFFFF", "#1A1AFF"),
]
LETTERS = "abcĉdefgĝhĥijĵklmnoprsŝtuŭvz"
EXAMPLES = {"a":"avo","b":"birdo","c":"citrono","ĉ":"ĉevalo","d":"domo","e":"elefanto",
 "f":"floro","g":"glaso","ĝ":"ĝardeno","h":"hundo","ĥ":"ĥoro","i":"insulo","j":"jako",
 "ĵ":"ĵurnalo","k":"kato","l":"libro","m":"maro","n":"nazo","o":"ovo","p":"pomo",
 "r":"rivero","s":"suno","ŝ":"ŝipo","t":"tablo","u":"urbo","ŭ":"aŭto","v":"vojo","z":"zebro"}
NAMES = {"a":"A","b":"Bo","c":"Co","ĉ":"Ĉo","d":"Do","e":"E","f":"Fo","g":"Go","ĝ":"Ĝo",
 "h":"Ho","ĥ":"Ĥo","i":"I","j":"Jo","ĵ":"Ĵo","k":"Ko","l":"Lo","m":"Mo","n":"No","o":"O",
 "p":"Po","r":"Ro","s":"So","ŝ":"Ŝo","t":"To","u":"U","ŭ":"Ŭo","v":"Vo","z":"Zo"}

def parse_srt(p):
    cues = []
    for block in p.read_text(encoding="utf-8").strip().split("\n\n"):
        lines = block.strip().split("\n")
        if len(lines) < 3: continue
        m = re.match(r"(\d+):(\d+):(\d+),(\d+) --> (\d+):(\d+):(\d+),(\d+)", lines[1])
        if not m: continue
        g = [int(x) for x in m.groups()]
        start = g[0]*3600+g[1]*60+g[2]+g[3]/1000
        end = g[4]*3600+g[5]*60+g[6]+g[7]/1000
        cues.append((start, end, " ".join(lines[2:])))
    return cues

def font(size, black=True):
    return ImageFont.truetype(BLACK if black else BOLD, int(size))

def star(d, cx, cy, r, fill, rot=-math.pi/2):
    pts = []
    for i in range(10):
        rad = r if i % 2 == 0 else r*0.48
        a = rot + i*math.pi/5
        pts.append((cx+rad*math.cos(a), cy+rad*math.sin(a)))
    d.polygon(pts, fill=fill)
    return pts

def face(d, cx, cy, s, speaking, t):
    # eyes + mouth, clean circles/arcs
    for dx in (-0.32, 0.32):
        d.ellipse([cx+dx*s-0.11*s, cy-0.28*s, cx+dx*s+0.11*s, cy-0.06*s], fill="#FFFFFF")
        d.ellipse([cx+dx*s-0.055*s, cy-0.225*s, cx+dx*s+0.055*s, cy-0.115*s], fill="#14142B")
    if speaking:
        o = 0.16*s*(0.7+0.3*math.sin(t*18))
        d.ellipse([cx-o, cy+0.08*s, cx+o, cy+0.08*s+2*o], fill="#14142B")
        d.ellipse([cx-o*0.55, cy+0.08*s+o*0.9, cx+o*0.55, cy+0.08*s+2*o], fill="#FF5C8A")
    else:
        d.arc([cx-0.28*s, cy-0.02*s, cx+0.28*s, cy+0.42*s], 15, 165, fill="#14142B", width=max(4,int(0.05*s)))
    for dx in (-0.58, 0.58):  # cheeks
        d.ellipse([cx+dx*s-0.13*s, cy+0.02*s, cx+dx*s+0.13*s, cy+0.22*s], fill="#FF8FB3")

def luma(d, cx, cy, s, speaking, t):
    """LUMA: magenta star teacher, yellow outline, tiny legs."""
    bounce = abs(math.sin(t*3.2))*14 if speaking else math.sin(t*2)*5
    cy -= bounce
    for dx in (-0.35, 0.35):
        d.line([cx+dx*s, cy+0.75*s, cx+dx*s, cy+1.25*s], fill="#14142B", width=int(0.14*s))
        d.ellipse([cx+dx*s-0.28*s, cy+1.18*s, cx+dx*s+0.34*s, cy+1.42*s], fill="#FFF200", outline="#14142B", width=5)
    star(d, cx, cy, s*1.18, "#FFF200")
    star(d, cx, cy, s*1.05, "#FF2E88")
    face(d, cx, cy, s*0.72, speaking, t)

def pipo(d, cx, cy, s, speaking, t):
    """PIPO: cyan ball learner, orange cap, striped belly."""
    bounce = abs(math.sin(t*4.0+1))*18 if speaking else math.sin(t*2+1)*5
    cy -= bounce
    for dx in (-0.4, 0.4):
        d.line([cx+dx*s, cy+0.8*s, cx+dx*s, cy+1.25*s], fill="#14142B", width=int(0.14*s))
        d.ellipse([cx+dx*s-0.3*s, cy+1.18*s, cx+dx*s+0.36*s, cy+1.42*s], fill="#FF2E88", outline="#14142B", width=5)
    d.ellipse([cx-s, cy-s, cx+s, cy+s], fill="#00C2FF", outline="#14142B", width=7)
    d.pieslice([cx-s, cy-s, cx+s, cy+s], 180, 360, fill="#FF6D00")
    d.ellipse([cx-0.62*s, cy+0.28*s, cx+0.62*s, cy+0.95*s], fill="#FFFFFF")
    face(d, cx, cy-0.05*s, s*0.78, speaking, t)

def confetti(d, t, seed, accent):
    import random
    rng = random.Random(seed)
    cols = ["#FFFFFF", accent, "#FFF200", "#00FF87"]
    for i in range(46):
        x = rng.random()*W; y0 = rng.random()*H
        y = (y0 + t*(30+rng.random()*50)) % H
        r = 7+rng.random()*15; c = cols[i % len(cols)]
        k = i % 3
        if k == 0: d.ellipse([x-r, y-r, x+r, y+r], fill=c)
        elif k == 1: d.rectangle([x-r, y-r*0.45, x+r, y+r*0.45], fill=c)
        else: d.polygon([(x, y-r), (x+r, y+r), (x-r, y+r)], fill=c)

def letter_for(text):
    m = re.match(r"^([A-ZĈĜĤĴŜŬa-zĉĝĥĵŝŭ]+)\.\s+(\S+)\.$", text.strip())
    if m and m.group(2).lower() in EXAMPLES.values():
        for k, v in EXAMPLES.items():
            if v == m.group(2).lower(): return k
    return None

def draw_picture(d, letter, cx, cy, s):
    """Clean geometric pictogram for the example word. s = half-size."""
    K = "#14142B"
    def ell(x0,y0,x1,y1,fill,outline=K,w=6): d.ellipse([cx+x0*s,cy+y0*s,cx+x1*s,cy+y1*s],fill=fill,outline=outline,width=w)
    def rect(x0,y0,x1,y1,fill,outline=K,w=6): d.rectangle([cx+x0*s,cy+y0*s,cx+x1*s,cy+y1*s],fill=fill,outline=outline,width=w)
    def poly(pts,fill,outline=K): d.polygon([(cx+x*s,cy+y*s) for x,y in pts],fill=fill,outline=outline)
    def line(pts,fill=K,w=8): d.line([(cx+x*s,cy+y*s) for x,y in pts],fill=fill,width=w,joint="curve")
    if letter=="a": # avo: grandfather, white beard + glasses
        ell(-.55,-.85,.55,.35,"#FFD9B3"); poly([(-.55,-.1),(.55,-.1),(.3,.95),(-.3,.95)],"#FFFFFF")
        ell(-.42,-.45,-.08,-.15,None); ell(.08,-.45,.42,-.15,None); line([(-.08,-.3),(.08,-.3)])
        ell(-.3,-.35,-.2,-.25,K,None,1); ell(.2,-.35,.3,-.25,K,None,1)
        d.arc([cx-.25*s,cy-.05*s,cx+.25*s,cy+.3*s],15,165,fill=K,width=6)
    elif letter=="b": # birdo
        ell(-.7,-.25,.45,.65,"#00C2FF"); ell(.25,-.75,.85,-.15,"#00C2FF")
        poly([(.8,-.55),(1.15,-.35),(.8,-.2)],"#FF6D00"); ell(.48,-.58,.62,-.44,K,None,1)
        poly([(-.65,-.1),(-1.1,-.55),(-.95,.25)],"#1A1AFF"); ell(-.45,-.05,.15,.45,"#FFF200")
        line([(-.1,.65),(-.1,.95)]); line([(.2,.65),(.2,.95)])
    elif letter=="c": # citrono
        ell(-.85,-.55,.85,.55,"#FFF200"); ell(-.95,-.15,-.7,.15,"#FFF200"); ell(.7,-.15,.95,.15,"#FFF200")
        poly([(0,-.55),(.45,-1.0),(.75,-.55)],"#00C853")
    elif letter in ("ĉ","z"): # ĉevalo / zebro
        base = "#FFFFFF" if letter=="z" else "#B5651D"
        poly([(-.2,-.95),(.45,-.7),(.75,.15),(.35,.3),(.1,-.25),(-.35,.95),(-.85,.95),(-.55,-.4)],base)
        poly([(-.2,-.95),(-.05,-1.2),(.25,-.85)],base); ell(.28,-.62,.42,-.48,K,None,1)
        ell(.55,-.05,.7,.1,K,None,1)
        if letter=="z":
            for x in (-.45,-.15,.15): line([(x,-.6),(x-.15,.6)],K,10)
        else:
            poly([(-.55,-.4),(-.2,-.95),(-.05,-.3),(-.3,.5)],"#5D3A1A")
    elif letter=="d": # domo
        rect(-.65,-.1,.65,.85,"#FFFFFF"); poly([(-.85,-.1),(0,-.85),(.85,-.1)],"#FF2E88")
        rect(-.18,.25,.18,.85,"#FF6D00"); rect(-.5,-.0,-.28,.25,"#00E5FF"); rect(.28,0,.5,.25,"#00E5FF")
    elif letter=="e": # elefanto
        ell(-.8,-.45,.55,.55,"#9AA7FF"); ell(.3,-.7,.9,.1,"#9AA7FF"); ell(.05,-.6,.55,0,"#C5CCFF")
        line([(.85,-.1),(.95,.55),(.7,.8)],"#9AA7FF",26); ell(.58,-.45,.72,-.31,K,None,1)
        rect(-.6,.45,-.35,.95,"#9AA7FF"); rect(.2,.45,.45,.95,"#9AA7FF")
    elif letter=="f": # floro
        line([(0,.15),(0,.95)],"#00C853",12); poly([(0,.55),(-.55,.35),(-.1,.8)],"#00C853")
        for a in range(6):
            import math; x=.42*math.cos(a*math.pi/3); y=-.35+.42*math.sin(a*math.pi/3)
            ell(x-.3,y-.3,x+.3,y+.3,"#FF2E88")
        ell(-.28,-.63,.28,-.07,"#FFF200")
    elif letter=="g": # glaso
        poly([(-.45,-.85),(.45,-.85),(.32,.85),(-.32,.85)],"#B3F0FF")
        poly([(-.4,-.25),(.4,-.25),(.32,.8),(-.32,.8)],"#00C2FF")
        line([(.15,-.85),(.55,-1.15)],"#FF2E88",12)
    elif letter=="ĝ": # ĝardeno: tree + flowers
        rect(-.12,.1,.12,.9,"#8D5A2B"); ell(-.75,-1.0,.75,.25,"#00C853")
        for x,y in [(-.4,-.6),(.3,-.75),(0,-.3),(.5,-.25),(-.55,-.2)]:
            ell(x-.13,y-.13,x+.13,y+.13,"#FF2E88")
        line([(-.85,.9),(.85,.9)],"#00C853",14)
    elif letter=="h": # hundo
        ell(-.75,-.3,.4,.6,"#FFB74D"); ell(.25,-.7,.85,-.05,"#FFB74D")
        ell(.3,-.85,.55,-.25,"#8D5A2B"); ell(.55,-.5,.68,-.37,K,None,1); ell(.78,-.32,.92,-.18,K,None,1)
        line([(-.7,-.2),(-1.05,-.65)],"#FFB74D",16); rect(-.55,.5,-.32,.95,"#FFB74D"); rect(.15,.5,.38,.95,"#FFB74D")
    elif letter=="ĥ": # ĥoro: music notes
        for x,y,c in [(-.5,.1,"#FF2E88"),(.35,-.35,"#1A1AFF")]:
            ell(x-.32,y+.35,x+.18,y+.75,c); rect(x+.1,y-.75,x+.2,y+.5,c)
            poly([(x+.1,y-.75),(x+.65,y-.55),(x+.65,y-.15),(x+.1,y-.35)],c)
    elif letter=="i": # insulo
        poly([(-.95,.65),(.95,.65),(.55,.95),(-.55,.95)],"#FFD54F")
        line([(0,.65),(.1,-.35)],"#8D5A2B",16)
        for dx,dy in [(-.75,-.65),(-.35,-.9),(.35,-.9),(.8,-.6)]:
            line([(.1,-.35),(dx,dy)],"#00C853",14)
        ell(-.08,-.42,.12,-.22,"#8D5A2B")
    elif letter=="j": # jako
        poly([(-.35,-.85),(.35,-.85),(.85,-.35),(.6,.05),(.45,-.1),(.45,.9),(-.45,.9),(-.45,-.1),(-.6,.05),(-.85,-.35)],"#00C853")
        line([(0,-.85),(0,.9)],K,6); poly([(-.35,-.85),(0,-.45),(.35,-.85)],"#FFF200")
    elif letter=="ĵ": # ĵurnalo
        rect(-.7,-.85,.7,.85,"#FFFFFF"); rect(-.7,-.85,.7,-.45,"#1A1AFF")
        for y in (-.2,.05,.3,.55): line([(-.5,y),(.5,y)],"#9AA7FF",9)
    elif letter=="k": # kato
        ell(-.6,-.55,.6,.65,"#FF9800"); poly([(-.55,-.4),(-.6,-.95),(-.15,-.65)],"#FF9800")
        poly([(.55,-.4),(.6,-.95),(.15,-.65)],"#FF9800")
        ell(-.35,-.2,-.18,-.03,K,None,1); ell(.18,-.2,.35,-.03,K,None,1)
        poly([(-.08,.08),(.08,.08),(0,.2)],"#FF2E88")
        for dy in (0,.18): line([(-.85,dy),(-.4,dy+.05)],K,5); line([(.85,dy),(.4,dy+.05)],K,5)
    elif letter=="l": # libro
        poly([(0,-.65),(-.75,-.85),(-.75,.75),(0,.55)],"#FF2E88")
        poly([(0,-.65),(.75,-.85),(.75,.75),(0,.55)],"#1A1AFF")
        poly([(0,-.5),(-.58,-.66),(-.58,.58),(0,.42)],"#FFFFFF")
        poly([(0,-.5),(.58,-.66),(.58,.58),(0,.42)],"#FFFFFF")
        for y in (-.3,0,.3):
            line([(-.45,y),(-.12,y+.08)],"#9AA7FF",8); line([(.12,y+.08),(.45,y)],"#9AA7FF",8)
    elif letter=="m": # maro: sea waves + boat sun
        ell(.35,-.95,.85,-.45,"#FFF200")
        for row,y in enumerate((-.25,.15,.55)):
            pts=[]
            import math
            for i in range(41):
                x=-.95+i*.0475; pts.append((x,y+.13*math.sin(i*.9+row)))
            line(pts,"#00C2FF" if row%2==0 else "#1A1AFF",20)
    elif letter=="n": # nazo
        poly([(0,-.9),(.35,.35),(.55,.6),(.2,.8),(-.35,.75),(-.5,.45),(-.15,.3)],"#FFD9B3")
        ell(-.32,.5,-.14,.68,K,None,1); ell(.22,.52,.4,.7,K,None,1)
    elif letter=="o": # ovo
        ell(-.55,-.85,.55,.85,"#FFFFFF"); ell(-.2,-.5,.05,-.1,"#FFF3E0",None,1)
    elif letter=="p": # pomo
        ell(-.65,-.45,.05,.85,"#FF1744"); ell(-.05,-.45,.65,.85,"#FF1744")
        line([(0,-.4),(0,-.8)],"#8D5A2B",11); poly([(0,-.75),(.55,-1.0),(.6,-.5)],"#00C853")
    elif letter=="r": # rivero: winding river between banks
        poly([(-.95,-.95),(-.25,-.95),(.25,-.3),(-.15,.35),(.35,.95),(-.95,.95)],"#00C853")
        poly([(.95,-.95),(.35,-.95),(.75,-.3),(.35,.35),(.85,.95),(.95,.95)],"#00C853")
        poly([(-.25,-.95),(.35,-.95),(.75,-.3),(.35,.35),(.85,.95),(.35,.95),(-.15,.35),(.25,-.3)],"#00C2FF")
        for x,y in [(0,-.6),(.35,0),(.15,.6)]: line([(x-.18,y),(x+.18,y)],"#FFFFFF",9)
    elif letter=="s": # suno
        import math
        for a in range(12):
            x1,y1=.68*math.cos(a*math.pi/6),.68*math.sin(a*math.pi/6)
            x2,y2=1.0*math.cos(a*math.pi/6),1.0*math.sin(a*math.pi/6)
            line([(x1,y1),(x2,y2)],"#FF6D00",16)
        ell(-.62,-.62,.62,.62,"#FFF200"); face(d,cx,cy,s*.55,False,0)
    elif letter=="ŝ": # ŝipo
        poly([(-.9,.35),(.9,.35),(.6,.85),(-.6,.85)],"#FF2E88")
        line([(0,.35),(0,-.9)],K,10); poly([(0,-.9),(0,.25),(.7,.25)],"#FFFFFF")
        poly([(0,-.7),(0,.25),(-.55,.25)],"#00E5FF")
        for x in (-.6,-.2,.2,.6): ell(x-.11,.48,x+.11,.7,"#FFF200")
    elif letter=="t": # tablo
        rect(-.9,-.25,.9,-.02,"#B5651D"); rect(-.75,-.02,-.55,.9,"#8D5A2B"); rect(.55,-.02,.75,.9,"#8D5A2B")
        ell(-.35,-.62,.35,-.25,"#00C2FF")
    elif letter=="u": # urbo
        for x,w,h,c in [(-.9,.5,.9,"#1A1AFF"),(-.35,.6,1.55,"#FF2E88"),(.3,.55,1.1,"#00C853")]:
            rect(x,.9-h,x+w,.9,c)
            for wy in range(3):
                for wx in range(2):
                    rect(x+.09+wx*(w-.3),.9-h+.15+wy*.32,x+.24+wx*(w-.3),.9-h+.32+wy*.32,"#FFF200",None,1)
    elif letter=="ŭ": # aŭto
        poly([(-.95,.35),(-.9,-.05),(-.45,-.12),(-.25,-.55),(.35,-.55),(.6,-.12),(.95,-.02),(.95,.35)],"#FF1744")
        rect(-.18,-.48,.3,-.14,"#B3F0FF")
        for x in (-.55,.55): ell(x-.24,.18,x+.24,.66,K); ell(x-.11,.31,x+.11,.53,"#FFFFFF",None,1)
    elif letter=="v": # vojo
        poly([(-.25,-.95),(.25,-.95),(.9,.95),(-.9,.95)],"#37474F")
        for y in (-.7,-.25,.25):
            w=.05+ (y+.95)*.05; rect(-w,y,w,y+.28,"#FFF200",None,1)
        poly([(-.95,.95),(-.25,-.95),(-.45,-.95),(-1.1,.95)],"#00C853")
        poly([(.95,.95),(.25,-.95),(.45,-.95),(1.1,.95)],"#00C853")
    else:
        ell(-.6,-.6,.6,.6,"#FFF200")

def draw_frame(t, cues, dur):
    cue = None; idx = -1
    for i, (s, e, txt) in enumerate(cues):
        if s <= t < e: cue, idx = (s, e, txt), i; break
    if cue is None:
        # gap: hold previous cue's scene, nobody speaking
        prev = [c for c in cues if c[1] <= t]
        cue = prev[-1] if prev else cues[0]
        idx = cues.index(cue); speaking = -1; local = 1.0
    else:
        speaking = idx % 2  # cues alternate teacher/learner
        local = min(1.0, (t-cue[0])/0.35)
    text = cue[2]
    letter = letter_for(text)
    if letter:
        pal = PALETTES[LETTERS.index(letter) % len(PALETTES)]
        seed = LETTERS.index(letter)*7+1
    else:
        pal = PALETTES[(idx//2) % len(PALETTES)]; seed = idx+3
    bg, card, ink, accent = pal
    img = Image.new("RGB", (W, H), bg)
    d = ImageDraw.Draw(img)
    # sunburst rays, clean triangles
    cx0, cy0 = W//2, 470
    for i in range(24):
        a1 = i*math.pi/12 + t*0.05; a2 = a1+math.pi/24
        d.polygon([(cx0, cy0), (cx0+1500*math.cos(a1), cy0+1500*math.sin(a1)),
                   (cx0+1500*math.cos(a2), cy0+1500*math.sin(a2))], fill=accent)
    d.ellipse([cx0-430, cy0-430, cx0+430, cy0+430], fill=bg)
    confetti(d, t, seed, accent)
    # ground stripe
    d.rectangle([0, 920, W, H], fill="#14142B")
    d.rectangle([0, 920, W, 936], fill="#FFF200")
    # pop-in scale (overshoot)
    pop = 1 + 0.25*math.sin(min(local,1)*math.pi)*(1-local)
    if letter:
        cw, ch = 880*pop, 640*pop
        x0, y0 = cx0-cw/2, 120
        d.rounded_rectangle([x0+18, y0+18, x0+cw+18, y0+ch+18], 56, fill="#14142B")
        d.rounded_rectangle([x0, y0, x0+cw, y0+ch], 56, fill=card, outline="#14142B", width=8)
        big = letter.upper()
        f = font(400*pop)
        d.text((cx0-210*pop, y0+ch*0.40), big, font=f, fill=ink, anchor="mm",
               stroke_width=6, stroke_fill="#14142B" if ink == "#FFFFFF" else ink)
        draw_picture(d, letter, cx0+235*pop, y0+ch*0.40, 150*pop)
        d.text((cx0, y0+ch*0.85), EXAMPLES[letter], font=font(96*pop), fill="#14142B", anchor="mm")
        # progress dots: 28 letters
        li = LETTERS.index(letter)
        for i in range(28):
            x = W/2 - 27*26 + i*52
            d.ellipse([x-13, 800, x+13, 826], fill="#FFF200" if i <= li else "#FFFFFF",
                      outline="#14142B", width=3)
    else:
        # title / recap card
        title = "LA ALFABETO" if idx < 6 else ("28 LITEROJ!" if "Dudek ok" in text or "tuta" in text else "BONE!")
        if "revido" in text: title = "ĜIS LA REVIDO!"
        cw, ch = 980*pop, 420*pop
        x0, y0 = cx0-cw/2, 190
        d.rounded_rectangle([x0+18, y0+18, x0+cw+18, y0+ch+18], 56, fill="#14142B")
        d.rounded_rectangle([x0, y0, x0+cw, y0+ch], 56, fill=card, outline="#14142B", width=8)
        d.text((cx0, y0+ch/2), title, font=font(120*pop), fill=ink, anchor="mm",
               stroke_width=5, stroke_fill="#14142B" if ink == "#FFFFFF" else ink)
        if idx >= 68:  # recap: all letters strip
            strip = " ".join(c.upper() for c in LETTERS)
            d.text((cx0, 800), strip, font=font(54), fill="#FFFFFF", anchor="mm",
                   stroke_width=4, stroke_fill="#14142B")
    luma(d, 300, 640, 150, speaking == 0, t)
    pipo(d, 1620, 650, 145, speaking == 1, t)
    d.text((300, 888), "LUMA", font=font(40), fill="#FFFFFF", anchor="mm", stroke_width=5, stroke_fill="#14142B")
    d.text((1620, 888), "PIPO", font=font(40), fill="#FFFFFF", anchor="mm", stroke_width=5, stroke_fill="#14142B")
    # subtitle plate
    if speaking >= 0:
        f = font(52, black=False)
        tw = d.textlength(text, font=f)
        if tw > W-240:
            f = font(52*(W-240)/tw, black=False); tw = d.textlength(text, font=f)
        d.rounded_rectangle([W/2-tw/2-36, 958, W/2+tw/2+36, 1046], 30, fill="#FFFFFF")
        d.text((W/2, 1002), text, font=f, fill="#14142B", anchor="mm")
    return img

def main():
    cues = parse_srt(SRT)
    dur = float(subprocess.check_output(
        ["ffprobe", "-v", "error", "-show_entries", "format=duration",
         "-of", "csv=p=0", str(WAV)]))
    dur = min(dur, cues[-1][1] + 2.0)
    print(f"{len(cues)} cues, {dur:.1f}s -> {OUT}")
    proc = subprocess.Popen(
        ["ffmpeg", "-y", "-f", "rawvideo", "-pix_fmt", "rgb24",
         "-s", f"{W}x{H}", "-r", str(FPS), "-i", "-",
         "-i", str(WAV), "-t", f"{dur:.2f}",
         "-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "19",
         "-preset", "medium", "-c:a", "aac", "-b:a", "160k",
         "-shortest", str(OUT)], stdin=subprocess.PIPE,
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    n = int(dur*FPS)
    for fr in range(n):
        proc.stdin.write(draw_frame(fr/FPS, cues, dur).tobytes())
        if fr % (FPS*30) == 0: print(f"  {fr//FPS}s")
    proc.stdin.close(); proc.wait()
    print("done", OUT)

if __name__ == "__main__":
    main()
