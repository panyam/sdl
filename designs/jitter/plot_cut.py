import math, sys
from statistics import NormalDist
N = NormalDist()
MED, P99, HIGH = 0.020, 0.120, 0.500
mu = math.log(MED); sg = (math.log(P99) - mu) / N.inv_cdf(0.99)
F = lambda x: 0.0 if x <= 0 else N.cdf((math.log(x) - mu) / sg)
Q = lambda p: math.exp(mu + sg * N.inv_cdf(p))

W, H = 760, 470
L, R = 64, 24
XMIN, XMAX = 0.002, 0.5
NB = 50
edges = [XMIN * (XMAX / XMIN) ** (i / NB) for i in range(NB + 1)]
X = lambda v: L + (math.log(v / XMIN) / math.log(XMAX / XMIN)) * (W - L - R)
BLUE, ORANGE, GREY, TXT, TXT2, GRID = "#257de0", "#f47230", "#8a8a8a", "#191919", "#666666", "#e6e6e6"

def ms(v): return f"{v*1000:.3g}ms"

def svg(low, path):
    a, b = F(low), F(HIGH)
    uncut = [F(edges[i+1]) - F(edges[i]) for i in range(NB)]
    def cut_share(i):
        lo, hi = max(edges[i], low), min(edges[i+1], HIGH)
        return 0.0 if hi <= lo else (F(hi) - F(lo)) / (b - a)
    cut = [cut_share(i) for i in range(NB)]
    clamp = [0.0 if edges[i+1] <= low else (F(edges[i+1]) - F(max(edges[i], low))) for i in range(NB)]
    spike = a
    ymax = max(max(cut), 0.06) * 1.12
    ticks = [t/100 for t in range(2, int(ymax*100)+1, 2)]
    cq = lambda p: Q(a + p * (b - a))
    panels = [
        ("Cut off and rescale (what #202 does)", cut, None, BLUE, cq(0.5), cq(0.99)),
        ("Clamp to the bound (rejected)", clamp, spike, ORANGE, max(Q(0.5), low), min(Q(0.99), HIGH)),
    ]
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" font-family="system-ui, -apple-system, Segoe UI, sans-serif" font-size="12">',
           '<style>text{paint-order:stroke;stroke:#ffffff;stroke-width:3px;stroke-linejoin:round}</style>',
           f'<rect width="{W}" height="{H}" fill="#ffffff"/>',
           f'<text x="{L}" y="24" font-size="15" font-weight="600" fill="{TXT}">{ms(low)} .. 500ms using lognormal(20ms, 120ms)</text>',
           f'<text x="{L}" y="42" fill="{TXT2}">Share of draws per bin, log scale. The dashed line is the curve before the cut. Exact shares from the CDF, not sampled.</text>']
    top0, ph, gap = 62, 158, 42
    for k, (title, shares, sp, col, p50, p99) in enumerate(panels):
        top = top0 + k * (ph + gap); base = top + ph
        Y = lambda s: base - min(s, ymax) / ymax * (ph - 18)
        out.append(f'<text x="{L}" y="{top+10}" font-weight="600" fill="{TXT}">{title}</text>')
        for t in ticks:
            out.append(f'<line x1="{L}" x2="{W-R}" y1="{Y(t):.1f}" y2="{Y(t):.1f}" stroke="{GRID}"/>')
            out.append(f'<text x="{L-8}" y="{Y(t)+4:.1f}" text-anchor="end" fill="{TXT2}">{t*100:.0f}%</text>')
        # bound shading
        out.append(f'<rect x="{L}" y="{top+16}" width="{X(low)-L:.1f}" height="{ph-16}" fill="#f2f2f2"/>')
        out.append(f'<text x="{X(low)-4:.1f}" y="{base-6}" text-anchor="end" fill="{TXT2}">below low</text>')
        for i, s in enumerate(shares):
            if s <= 0: continue
            x0, x1 = X(edges[i]) + 1, X(edges[i+1]) - 1
            out.append(f'<rect x="{x0:.1f}" y="{Y(s):.1f}" width="{x1-x0:.1f}" height="{base-Y(s):.1f}" fill="{col}"><title>{ms(edges[i])}-{ms(edges[i+1])}: {s*100:.2f}%</title></rect>')
        if sp:
            x = X(low); top_y = Y(sp)
            out.append(f'<rect x="{x-3:.1f}" y="{top_y:.1f}" width="6" height="{base-top_y:.1f}" fill="{col}" rx="1"><title>exactly {ms(low)}: {sp*100:.1f}%</title></rect>')
            label = f"{sp*100:.1f}% of draws are exactly {ms(low)}" + (" (bar clipped)" if sp > ymax else "")
            out.append(f'<text x="{x+8:.1f}" y="{top+30}" fill="{TXT}">{label}</text>')
        # uncut outline
        pts = []
        for i, s in enumerate(uncut):
            pts += [f"{X(edges[i]):.1f},{Y(s):.1f}", f"{X(edges[i+1]):.1f},{Y(s):.1f}"]
        out.append(f'<polyline points="{" ".join(pts)}" fill="none" stroke="{GREY}" stroke-width="1.5" stroke-dasharray="4 3"/>')
        out.append(f'<line x1="{L}" x2="{W-R}" y1="{base}" y2="{base}" stroke="{TXT2}"/>')
        for v, name in ((p50, "p50"), (p99, "p99")):
            out.append(f'<line x1="{X(v):.1f}" x2="{X(v):.1f}" y1="{top+16}" y2="{base}" stroke="{TXT}" stroke-width="1" stroke-dasharray="2 2"/>')
            out.append(f'<text x="{X(v)+4:.1f}" y="{top+48 if name=="p50" else top+64}" fill="{TXT}">{name} {ms(v)}</text>')
    # x axis
    base = top0 + 2 * ph + gap
    for v in (0.002, 0.005, 0.01, 0.02, 0.05, 0.1, 0.2, 0.5):
        out.append(f'<line x1="{X(v):.1f}" x2="{X(v):.1f}" y1="{base}" y2="{base+4}" stroke="{TXT2}"/>')
        out.append(f'<text x="{X(v):.1f}" y="{base+17}" text-anchor="middle" fill="{TXT2}">{ms(v)}</text>')
    out.append(f'<text x="{(L+W-R)/2}" y="{base+34}" text-anchor="middle" fill="{TXT2}">latency drawn</text>')
    out.append('</svg>')
    open(path, "w").write("\n".join(out) + "\n")

d = sys.argv[1]
svg(0.005, d + "/lognormal-cut-5ms.svg")
svg(0.015, d + "/lognormal-cut-15ms.svg")
