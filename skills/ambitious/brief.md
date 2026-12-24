# Brief for one agent of an ambitious round

Copy this, fill in the parts in <angle brackets>, and drop what doesn't apply. Keep the paragraphs without brackets as they are.

---

**The goal: <what is true when it works, in one sentence with a number>.** Today: <how it goes now, step by step, with what each step costs>.

**The number to reach: <target>.** Now it is <number>, measured with `<command>` on <real work>. <What it blocks, and how often it is paid.>

**What is asked.** The target sounds delusional, and is meant to. Small steps have each taken ten or twenty percent off, and the whole is still far too slow, so another ten percent is a failure here. Go at it as if a very good engineer had looked at this for a day and said "there is a factor of ten in here", without having time to say where: find it. If tuning can't get to the number, build the thing anew: how would it look if it were designed today for that number alone? You may throw away what is there, our tools and habits included, and bring in what other fields do.

Work like this:

1. Measure where the time, money or tokens really go, from the records and from runs of your own. Believe those over anything in this brief, and over what our documents say.
2. Write down three designs that could reach the target, one of them from the ground up. Pick by the numbers, not by the size of the change.
3. Build it in steps that each work, use it on real work, measure again. What counts is a number from real work, before and after, in code that can be merged. A plan or a prototype on the side counts for nothing.
4. When you reach the target, go on: what is the next thing in the way? When you fall short, say by how much and what stands in the way, with its measure. If you find after an honest try that the work is a long tail with no shared cause, stop and say so.

**Ideas, not orders:** <two or three you have, and what you already ruled out, with why>.

**What may not give.** <What must stay true: behaviour, data, public interfaces, the checks.> The checks must go on catching what they catch now. Prove it for what you change: plant ten faults of different kinds, show that each is still caught, and take them out again. When you meet a mistake, make it impossible (a type, a lint, a test) before you write it down as advice; every fault you find becomes a test.

**Your area.** You own <files, tools>. <Others> belong to other agents. Don't push, deploy, or touch anything outside your worktree unless this says so: <what is allowed>.

**How you work with the rest.** Others change this repo while you work: merge the main branch into yours at every step. Commit each step. A step that is useful by itself you hand over at once (<how>) and go on. Keep your notes current in <file>, with numbers and the exact next step. When your context passes 150,000 tokens, bring the notes up to date, commit, and end with the line FRESH: you start again from them with an empty context. Several commands in one call, output cut to what you need, no whole files.

**Report**, in ten lines: the number before and after with the command that shows it, what landed, what fell short and why, what is untested, what you would do next.
