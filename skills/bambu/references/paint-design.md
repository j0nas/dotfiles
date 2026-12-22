# Designing paint schemes that don't read as generated

Read this before choosing colours or graphics for a model. The sources are at the end.

## Start from the object

Name the object's subject, its job and its vernacular before picking a colour. The vernacular is
where distinctive choices come from (Anthropic's frontend-design skill makes the same point for
web pages). For a mechanical object, that means machinery and robotics:

- industrial robot colours: KUKA orange, FANUC yellow, ABB white, Yaskawa blue, often with black
  or graphite joints;
- safety marking (ISO 3864, ANSI Z535): yellow with black for caution and pinch points, orange for
  machine parts that can cut or crush, black-and-yellow stripes around hazard zones;
- stencilled labels and part numbers in a DIN 1451 style face (macOS has
  `/System/Library/Fonts/Supplemental/DIN Condensed Bold.ttf`);
- rubber grip pads where the object touches things.

For a theme (a season, a holiday), look for the theme in the object's own shapes before reaching
for its stock graphics: a palm outline that reads as a mitten makes knitwear a better Christmas
idea than snowflake clip art, and nothing on a hand asks for tartan.

Ask Jonas which filaments he has or plans to load; a scheme built on colours he doesn't own is
a wasted round.

## Rules

1. **Colour follows parts.** Break colour where the object already breaks: a separate component,
   an edge, a step, the boundary of a flat face. Real products change colour at part lines
   (two-shot moulding, separate panels). In FDM a boundary on a flat top or bottom skin is crisp,
   while one across a sloped wall shows layer steps. A graphic floating in the middle of a surface
   needs a real-world precedent (a hazard band, a racing stripe, a stencilled label, a knitted
   motif).
2. **Every mark encodes something.** Function (grab here, this ring pulls that finger, moving
   versus fixed), a convention people recognise, or identity (left/right, a part number). If you
   can't say in one sentence what a mark tells the viewer, cut it.
3. **One bold move.** Let one element be the memorable thing and keep the rest quiet. Liveries use
   a rough rule of three colours or fewer; one colour should dominate (about 2:1 over the others).
   Using all available slots is not a goal unless the brief asks for intricacy.
4. **Neighbours need value contrast.** Adjacent zones of similar lightness merge at a distance
   (F1Technical: commentators confused two cars because their front wings matched). Check the
   render in greyscale.
5. **Check every angle on the 3D model**, including the underside and three-quarter views. Both
   livery designers interviewed say a layout that works in 2D or from one angle fails on the body.
   Check too what stays visible: parts often cover each other's top faces, and a motif on a hidden
   face shows only as specks between the covering parts.
6. **Scale for the nozzle.** At 0.6 mm a painted stroke fills solid only from ~3 mm wide. Prefer
   bold shapes and rhythmic patterns (stripes, bands, checks, charted motifs on a 3 mm grid). For
   lettering, use a big cap height (~18 mm) and dilate the glyph mask ~0.5 mm before painting.
7. **Paint stays off load-bearing parts.** Two painted colours meet side by side in each layer,
   joined only along that edge, so a boundary that crosses a thin part cuts it through: a handle
   with painted rows across its 2.5 mm rails split at those rows on the first print. Print thin
   rails, links, handles and clips in one colour, and keep paint, at its full depth
   (`mmu_segmented_region_max_width`), several mm clear of where such a part joins the body
   (8 mm worked); check that in the sliced G-code. Put pattern on thick surfaces, where it is
   skin over solid material.

## Intricate and themed schemes

- **One grid for every motif.** Put every pattern on one stitch grid (3.0 x 2.7 mm, about real
  colourwork's 1.1:1; `patterns.py`): a central motif, a scattered field around it, a lattice on
  the underside, a check row on the walls, stripes on a handle. Different motifs per zone read as
  one design when they share the grid and the colour rule.
- **Dark ground, light pattern.** Pair each knitted area's dark ground with one light pattern
  colour, and never let two darks touch without a light row between them (Fair Isle practice).
  This satisfies the value-contrast rule by construction.
- **Each colour gets a job**, by part role: ground, pattern yarn, mechanism, grip, moving parts.
- **Whole motifs only.** Place an isolated motif only where the whole stitch fits at least ~2.6 mm
  inside the face; a stitch cut by a fillet reads as a sliver.
- **Walls take patterns well.** On vertical walls, row boundaries fall on layer lines and column
  boundaries follow the perimeter precisely, so checks print crisply. Index columns by arc length
  around the outline (`Outline`), not by angle or x/y.
- Patterns that read wrong in renders: a white band with a check row reads as a film strip (one
  check row between plain rows reads as a side seam); many colours in one-row stripes read as a
  cracker or barber pole (one ground with an accent row every fourth reads calm); dots on every
  small part read as dice (solid caps are calmer).

## My defaults (avoid unless the brief asks for them)

- sci-fi "tech" emblems: hexagon cores, circuit-trace lines, chevrons pointing at things, glowing
  cyan accents, "energy" rings, little light panels;
- a rim and seam traced parallel to a face's outline where the object has no panel line (reads as
  a sticker border);
- a centred badge on the largest flat face;
- a different motif on every surface without a shared system;
- filling every available filament slot by default.

## What Jonas has liked

- Bold rhythmic patterns that follow a part and say how it is used, such as 45-degree hazard
  stripes on the part you hold. Patterns impractical to brush by hand in Studio are where
  programmatic painting earns its keep.
- A charted knitwear scheme: one stitch grid, dark ground with light motifs, colour by part role.
  He called it tasteful.
- The pared-down second print of that scheme: one colour per part, pattern only on the thick main
  body, one colour dropped because it looked bad in the mix. He called it perfect.
- Disliked: generic sci-fi emblems (a hexagon core with chevrons and "power lines" read as slop).
- Disliked: a quote printed on the underside of a deck box, and a single plain colour band as the
  only wall decoration ("can do something more intricate"; print time is no object to him). Walls
  take full patterns: a woven sash band plus a lattice on recessed panels came to ~10 h on the H2C.

## Process

1. Brief: subject, job, vernacular or theme, the filaments available.
2. Map the canvas: components (separate parts), flat faces (where cheap, crisp detail goes), and
   which faces stay visible.
3. Plan two or three directions, each as a short sheet: slot roles with named colours, the one
   bold move, and what each mark means. Compare every line against the defaults list above and
   rework what you'd have produced for any similar object.
4. Render each direction from several angles in its planned colours, plus greyscale. Show Jonas
   and let him pick before painting the final file.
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
