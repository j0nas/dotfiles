# Redoing a thing

For something that works, more or less, and should be far better. The danger is the old version: whoever reads it first ends up with the same thing, tidied. Whoever made a design doesn't judge it, and the first version that works is the halfway point.

## 1. One page: what it is for

Write this page before any design, and keep it to a page:

- **Purpose**: who uses it, when, and what they want to be done with. Watch or walk through one real use from start to end.
- **Hard limits, each with its source**: physics, law, the machine or platform it is made on, budget, and promises to people who already have it (a format, an interface, parts that must fit, links, saved data).
- **What is wrong now**: use the old one as its user would (run it, render it, read it aloud, hold it) and say plainly what is mediocre. Add complaints, returns and bug reports.
- **Habits**: everything that is there only because the last version had it. All of it may go.

Check the limits that matter most. A number an earlier model wrote down with confidence is not a measurement, and a reason in a document may have been made up after the choice. Move what doesn't hold to the habits.

Then go deeper before going bigger, in a few lines on the same page (after Felix Rieseberg's [tutorial](https://felixrieseberg.com/how-to-be-more-ambitious-a-tutorial-for-humans-with-models)):

- **Up**: what does the user want to happen after this is done? Would something else get them there better?
- **Down**: what would a leading professional do here that nobody asked for? Which methods and tools, by name, and what is the rawest material to work from?
- **Across**: say the job as a verb instead of a noun, and see who else does that for a living. A review is getting busy people to believe a story about cause and effect.
- **Proof**: what outside the model would show that the result is right?

Ask for what an expert does, never for the voice of one: told to be a professional, a model often changes its vocabulary and keeps its method.

## 2. The bar

Look up the best examples there are of this kind of thing, in its own field and in one other, and say what makes them good. Then write three to six criteria that somebody else could check, at least one of which sounds delusional: half the parts, no manual, done in one step, a stranger gets it right the first time.

- "Cleaner" and "more modern" are not criteria, and neither is praise like "museum quality" or "world class": in Anthropic's trials such a phrase drew the designs towards one look. Say what one would see or count.
- Weigh most what models do poorly by themselves (a new idea, character, a whole that hangs together), least what they do anyway (it works, it is tidy). Name the marks of the generic answer in this field, and count them against a design.
- Give each criterion a floor. Below any one floor the whole fails, however good the rest is.
- Settle how each will be checked before anything is built: the builder proposes, the critic objects.

## 3. Three designs

Three designs that differ in their idea, made by agents (or passes) that get the page and the bar but **not the old solution**. Ask one of them what it would take for most of the thing not to be needed at all.

This step is for a thing whose idea is in question. Where the idea is right and only the making was poor, one design will do.

Bring them to the same level, far enough to be looked at: a render, a clickable page, a sample chapter, the interface with a caller. Hold them against the criteria, with the old version in the row beside them, and hunt for the reason each would fail in use. The judge writes down how it will score before it sees them, and reads or tries each one fully. Then choose one as the base and graft on what the others did better; don't take a vote or an average. Only now let the designers see the old version, once, for what it did better than theirs.

Where taste or customers decide, the user picks, from pictures or the real thing. Otherwise pick by the criteria, say why in two lines, and go on.

## 4. Build it whole

Build the new one beside the old one, complete with its dull parts: errors, edges, sizes, instructions, tests. Take over an old piece only if it would be written the same way today. No layer on top of the old, no switch between the two that outlives the change.

## 5. Judge, and go round again

- Look at the real thing at real size in real use, not at the code or the description of it.
- Give it to a critic with an empty context that knows the page and the bar and hasn't seen how it was made. It has to use the thing, corners included, and write down what it finds before it gives any verdict. Ask for the biggest thing between this and the bar, and what an expert would be embarrassed by. Mend that first. Again, with a new critic.
- Critics are too kind: left alone they find a real fault and then talk themselves out of it. Show each one two or three examples with the scores they deserve (the old version is one), and tell it that a fault it names stays a fault. Read its first report yourself; where it judges otherwise than you or the user would, mend its brief before going on.
- After each round decide: refine while the scores rise, change direction when they stall. Keep every version, since the best is sometimes one from the middle. Anthropic took five to fifteen rounds for a web page; after five, say whether the next one would still pay.
- Say what the critic can't sense, such as sound, touch, strength or wear, and leave that to a test in the world or to the user.
- Hold old and new side by side for a judge who isn't told which is which. If the old one wins anywhere, find out why.
- Stop when the criteria are met and a new critic finds only trifles. If two rounds move nothing, the idea is the limit: name the assumption they shared, test it, and go back to step 3 with the answer.

Test what can be tested, and say what only the world can: a print, a customer, a week of use. Give the user that list, shortest test first.

## 6. Finish

Keep the promises from step 1 (move the data, keep the interface, make the old parts fit) and prove each one. Then take the old version out, with its documents and its special cases. Faults found on the way become a type, a check or a test. Tell the user: old and new side by side, each criterion with its answer, what fell short, what is untested.

What the first run showed:

- Five designs were made for the wrong way of mounting the thing, before a photo of it in use settled the matter. Ask for a photo or a recording of the thing in use, and what annoys about it, before the first design.
- Judges who compared the designs blind with the best that can be bought rejected ornament their designers had scored highly. Put the best bought alternative in every comparison.
- A target set early ("nothing is lifted over more than 15 mm") ruled out the very thing the user missed: an edge that keeps bottles in. Ask of each criterion what it forbids, and make the user's main annoyance the first one, measured.
- A simulation gave the annoyance a number, and its designs were soon tuned to the cases they had seen. Judge on fresh cases, and look for a fault in the model when something never fails.
