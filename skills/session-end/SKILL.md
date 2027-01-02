---
name: session-end
description: Close out the session log. Writes this session's entry in each project it changed, finishes every draft other sessions left unfinished, brings what the session made stale up to date, and commits and pushes its work.
argument-hint: "[session id of a leftover draft]"
---

Close out the session log: this session's entries first, then every draft another session left unfinished, then whatever this session's work made stale, and last the commits.

Session id given, if any: $ARGUMENTS

A session id is another session whose draft was left unfinished. Do only that one: add `--session <id>` to the `llm-log` commands in steps 1 to 5 and write its entries from that draft's notes alone, since this session never saw that conversation. Then stop.

## This session

1. Run `llm-log show`. It prints the session's draft notes and any entries it already has, in every project it has logged in.
2. Work out which projects get an entry: each one `show` names, and any other repo this session changed, with or without notes. A project that was only read gets none, and neither does one whose notes all turned out to be about another, or whose entry already says it all. Decide this yourself rather than asking.
3. For each project, write the entry's body from the notes and from what this session did there, holding only what concerns that project. What spans projects goes where the change landed, with a one-line pointer in the other only if someone working there would need it. Name the other projects' entries in a closing line (`Also: touchup, 2026-11-05-<slug>`). Use these sections, leaving out any that would be empty:
   - `## Decisions`: what was chosen, why, and what was rejected.
   - `## Learnings`: gotchas and facts worth knowing next time.
   - `## Dead ends`: what was tried and why it failed.
   - `## Open`: what is unfinished or still to decide. In a project with a `backlog/` folder each such item is a task there (`backlog search` first, then `backlog task create`), and this section only names their ids.
   - `## Closes`: items an earlier entry of this project lists as open that this session finished, each with that entry's slug. Earlier entries stay as written, so this line is how a reader learns the item is done.

   Write tersely and plainly, without flair: one line per bullet where possible, the reason as a clause rather than a sentence, and a pointer to a doc that already explains something instead of restating it. Each bullet has to make sense to a reader new to the project who never saw this session: name the bug, file, device or setting it refers to, and spell out what a term means if this session coined it. The file must stand on its own, since Claude Code deletes transcripts after 30 days. Where the project has this session's entry already, write only what is new since: `finish` adds it under a `## <date>, resumed` heading.
4. For each entry, choose a slug that names what the session did or decided (for example `wall-brackets-replace-rear-posts`), a title of at most 80 characters, and a one-sentence summary of at most 240 characters for the index: what changed or was decided, and what is left open. An entry that exists keeps its title and file name, so there the summary covers old and new.
5. From each project's folder, pipe the body to `llm-log finish --slug <slug> --title "<title>" --summary "<summary>"`, through a quoted heredoc (`<<'EOF'`) so the shell leaves the text alone: `cd <project> && llm-log finish … <<'EOF'`. It writes the file, adds or updates that project's INDEX.md line and deletes that project's draft, and it says which other projects still hold this session's notes. A project that gets no entry keeps its draft: delete this session's file in its `llm-sessions/.drafts/`. If it reports the slug as taken, choose another. To correct an entry you just wrote, run it again with `--replace`, the whole body and the slug and title the entry has.

## Drafts other sessions left

A session that ends without this command leaves its draft behind, in any project, and nobody comes back for it.

6. Run `llm-log drafts --all`. Each line is `<project>: <session id> (started <date>, <n> notes, last note <age> ago, session active <age> ago)`, for every project a session of the last 30 days logged in.
7. Finish each one, unless its last note or its session's activity is under two hours old: that session may still be at work, so leave its draft and name it in your report.
   - `cd <project> && llm-log show --session <id>` prints its notes and entries, in every project that session logged in. Give each project with a draft its entry.
   - Write the entry from the notes alone. You never saw that conversation, so add nothing the notes don't say. The project's `git log` around the draft's dates can settle whether an open item was done since; say "open when the session ended" where you can't tell.
   - Finish it as in steps 4 and 5, with `--session <id>` on `llm-log finish`.
   - A draft with no note worth keeping gets no entry: delete its file in `<project>/llm-sessions/.drafts/`.

## What went stale

8. Look for what this session's work, or the entries just written, now contradicts, and correct it where it lives:
   - **Memory.** A memory file of the project that this session's decisions contradict: update it or delete it, and its line in `MEMORY.md`.
   - **Things left running.** Watchers and monitors this session started, and worktrees whose branches are merged.
   - **Tasks and the project board.** Each project under `~/Desktop/projects` that got an entry keeps its state in its own `backlog/`, which the board reads. `cd <project> && project-board show` prints it. Bring the tasks up to date with `backlog`: `-s Done --final-summary "…"` on what this session finished, new tasks for what it left, `project-board set --stands` for where the work stands now (naming files and devices) and `--status` when the state changed (active, waiting, paused, idea, live, done, dropped). A folder with no backlog gets one with `project-board init` (`--local` when the repo is public or someone else's). `show` also lists the notes Jonas left for Claude; answer any this session dealt with (the project-board skill).
   - **Tracked files.** A docs page in a repo belongs to the project. Update it only where the project's rules have sessions keep it current. Otherwise name it for the user.

## Commit and push

9. In each repo this session changed, commit its work and push it, without asking, wherever there is precedent: Jonas has had a session commit and push there before. Most projects have it. The project's CLAUDE.md, its session log or pushed commits from the days of earlier entries show it.
   - Do it the way it was done before: the same branch or pull request, the project's checks and message style. Where earlier sessions only committed, only commit. A project rule against pushing, or for asking first, still holds. On a work Mac (`chezmoi execute-template '{{ .profile }}'`), show the diff and ask before committing in the chezmoi source dir, which is public.
   - Stage by name what this session changed, `backlog/` included unless git ignores it. Edits that aren't this session's stay uncommitted.
   - Then check that the push arrived (`git status -sb`). A failing check or a rejected push gets fixed or reported, never bypassed.
   - Without precedent, or when the work is unfinished, leave it uncommitted and ask in the report.

## Report

10. Tell the user: each entry's path and index line, any draft left because its session may still be running, what was stale, saying which of it you corrected and which needs them, and what was committed and pushed (repo, hash) or left uncommitted and why.
11. In T3 Code (a `t3_thread_organize` tool is available, perhaps deferred), settle this thread last: call it with `action: "settle"` and no `threadId`. The settle applies when the turn ends. Skip it when step 10 left something for the user to act on.
