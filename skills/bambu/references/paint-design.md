# Designing paint schemes that don't read as generated

Read this before choosing colours or graphics for a model. It comes from the first painted
model (the 4-finger mechanical hand, 2026-12-07) and the sources at the end. Jonas's verdict on
that first design: the hazard stripes on the handle were great ("I don't even think there's a
tool in Bambu Studio that'd let me do that"); the hexagon core with chevrons and "power lines" on
the back of the palm "reads as pure slop".

## Start from the object

Name the object's subject, its job and its vernacular before picking a colour. The vernacular is
where distinctive choices come from (Anthropic's frontend-design skill makes the same point for
web pages). A mechanical hand belongs to machinery and robotics:

- industrial robot colours: KUKA orange, FANUC yellow, ABB white, Yaskawa blue, often with black
  or graphite joints;
- safety marking (ISO 3864, ANSI Z535): yellow with black for caution and pinch points, orange for
  machine parts that can cut or crush, black-and-yellow stripes around hazard zones;
- stencilled labels and part numbers in a DIN 1451 style face (macOS has
  `/System/Library/Fonts/Supplemental/DIN Condensed Bold.ttf`);
- rubber grip pads where the object touches things.

Ask Jonas which filaments he has or plans to load; a scheme built on colours he doesn't own is
a wasted round.

## Rules

1. **Colour follows parts.** Break colour where the object already breaks: a separate component,
   an edge, a step, the boundary of a flat face. Real products change colour at part lines
   (two-shot moulding, separate panels). In FDM a boundary on a flat top or bottom skin is crisp,
   while one across a sloped wall shows layer steps. A graphic floating in the middle of a surface
   needs a real-world precedent (a hazard band, a racing stripe, a stencilled label).
2. **Every mark encodes something.** Function (grab here, this ring pulls that finger, moving
   versus fixed), a convention people recognise, or identity (left/right, a part number). If you
   can't say in one sentence what a mark tells the viewer, cut it.
3. **One bold move.** Let one element be the memorable thing and keep the rest quiet. Liveries use
   a rough rule of three colours or fewer; one colour should dominate (about 2:1 over the others).
   Using all five slots is not a goal.
4. **Neighbours need value contrast.** Adjacent zones of similar lightness merge at a distance
   (F1Technical: commentators confused two cars because their front wings matched). Check the
   render in greyscale.
5. **Check every angle on the 3D model.** Back of the hand, palm side, three-quarter. Both livery
   designers interviewed say a layout that works in 2D or from one angle fails on the body.
6. **Scale for the nozzle.** At 0.6 mm a painted stroke fills solid only from ~3 mm wide; a 2.2 mm
   stroke sliced as two wall loops with a gap (seen in the G-code render of a stencilled letter).
   Prefer bold shapes and rhythmic patterns (stripes, bands, checks). For lettering, use a big cap
   height (18 mm on the hand) and dilate the glyph mask ~0.5 mm before painting.

## My defaults (avoid unless the brief asks for them)

These appeared in the first design without a reason specific to the object:

- sci-fi "tech" emblems: hexagon cores, circuit-trace lines, chevrons pointing at things, glowing
  cyan accents, "energy" rings, little light panels;
- a rim and seam traced parallel to a face's outline where the object has no panel line (reads as
  a sticker border);
- a centred badge on the largest flat face;
- a different motif on every surface;
- filling every available filament slot.

## What worked and why

The handle's 45° yellow/graphite hazard stripes: a real convention for a grab or caution zone,
applied to the part people actually hold, following the rails with a constant rhythm, bold enough
to print cleanly, one motif repeated. Hand-brushing this in Studio would be impractical, which is
where programmatic painting earns its keep.

Orange fingertips matching orange pull rings: the colour says which ring moves which finger.

Round two (same night) applied these rules and produced three directions that all read as
designed objects: "Shop robot" (orange body, graphite joints and fingertip pads, yellow rings,
stencilled R/L in DIN Condensed on the pinky-side wrist corner), "Signal" (grey and black, red
only on fingertips and their rings) and "Tendon code" (each ring matches its fingertip, yellow to
red across the fingers). Every boundary was a part boundary, the knuckle-housing line, a flat top
face or a thumb height band. Fewer colours also printed faster: 4h28 for three colours against
5h25 for the first five-colour design. Jonas's pick is not known yet; record it here when it is.

## Themed and intricate schemes (round three: Christmas, "Selbu")

Jonas asked for a Christmas version with intricate patterns, print time no object, and five
named filaments (silk red, pearl white, navy glitter, magic green, silk gold). What worked:

- **Look for the theme in the object's own shapes.** The hand's palm outline is a mitten and
  the thumb is a stocking, so the theme became Norwegian Selbu knitwear instead of generic
  Christmas graphics (snowflakes, candy canes, holly). Nutcracker and tartan were weaker because
  nothing on the hand asks for them.
- **One grid unifies many motifs.** Every pattern sits on one stitch grid (3.0 x 2.7 mm, about
  the 1.1:1 of real colourwork): rose, lice dots, lattice, side-seam checks, cuff rows,
  stocking bands. Different motifs per zone read as one garment because they share the grid
  and the colour rule. Charts are drawn the way knitters draw them, in code (`knit.py`).
- **Dark ground, light pattern.** With three darks (red, navy, green) and two lights (white,
  gold), every knitted area pairs one dark with one light, and no two darks touch without a
  light row between. That is Fair Isle practice and it satisfies the value-contrast rule.
- **Each colour gets a job.** Red ground, white pattern yarn, navy mechanism (knuckle housing,
  links, plates), green cuff, gold pull rings plus the cuff's pin rows.
- **Whole stitches only near edges.** Isolated motifs (lice dots) are placed only where the
  whole stitch fits at least 2.6 mm inside the silhouette; a stitch cut by a fillet reads as
  a sliver.
- **Walls take patterns well.** On vertical walls, row boundaries fall on layer lines and
  column boundaries follow the perimeter precisely, so checks print crisply. Index columns by
  arc length around the outline (`Outline` in `knit.py`), not by angle or x/y.
- Critique from renders, round by round: a white band with checks on the wall read as a film
  strip (one check row between plain rows reads as a seam); five colours in one-row cuff
  stripes read as a cracker (green with a gold row every fourth reads calm); dotted fingertips
  read as dice (white tips, like the stocking toe, were the "remove one thing").
- Cost: 6h57 and 232 tool changes for both hands and thumbs, 146 g of filament. Colour bands
  across curved surfaces need the mesh cut along them first (see the slicer-stall pitfall in
  SKILL.md).

## Process

1. Brief: subject, job, vernacular, the filaments available.
2. Map the canvas: components (separate parts) and flat faces (where cheap, crisp detail goes).
3. Plan two or three directions, each as a short sheet: slot roles with named colours, the one
   bold move, and what each mark means. Compare every line against the defaults list above and
   rework what you'd have produced for any similar object.
4. Render each direction from three angles in its planned colours, plus greyscale. Show Jonas and
   let him pick before painting the final file.
5. Paint, slice, report the time cost, render the G-code top view.
6. Before handing over, remove one thing (Chanel's mirror rule, quoted in frontend-design).

## Sources

- Anthropic, [frontend-design skill](https://github.com/anthropics/skills/tree/main/skills/frontend-design):
  ground choices in the subject, structure as information, spend boldness in one place, review a
  plan against generic defaults before building.
- [F1Technical, livery design of an F1 car](https://f1technical.net/features/3758) (Midland M16):
  design on a 3D model, simple schemes read at distance, matching neighbouring colours confuse.
- [Porsche, Andy Werner on race car liveries](https://www.porsche.com/stories/design/how-to-design-a-porsche-racecar-livery-with-andy-werner/):
  work in 3D from the start, present three or four tested options.
- Livery practice summaries ([Dakins Design](https://www.dakinsdesign.com/news/how-race-car-livery-design-helps-your-brand-stand-out),
  [Vinyl Frog](https://www.vinylfrog.com/en-gb/blogs/car-wrap-tips/race-car-wrap-designs)):
  follow body lines, check front/rear/side/top, three colours or fewer.
- Safety colours: [ISO 3864](https://en.wikipedia.org/wiki/ISO_3864),
  [ANSI Z535.1 summary](https://blog.ansi.org/ansi/ansi-z535-1-2022-safety-colors-standard/).
- Gundam colour analysis ([Wave Motion Cannon](https://wavemotioncannon.com/2016/11/29/the-white-devil-and-the-gundam-triad/)):
  white dominant with triad accents, about two-to-one; a fan's reading, not the designer's.
- Robot maker colours: [KUKA brand](https://kuka.com/ar-ae/company/about-kuka/brand/orange-intelligenz),
  [Robotiq on FANUC](https://blog.robotiq.com/its-easy-being-green-for-fanucs-new-cobot).
