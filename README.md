# dv

A local place to review code and work with Claude Code, in the browser - a
phone's too.

- **Diff** - your changes, a branch, any commits or a pull request as GitHub
  shows it - nothing checked out - with comments on any line
  that can be added to a message for Claude. Markdown takes them read
  rendered as well, and any file takes one on the file itself - a picture or
  something binary included.
- **Files** - the whole repository, or any branch or commit, to read and
  comment on.
- **Agent** - Claude Code's sessions beside the code, on Claude or on the GPT
  models of your Codex sign-in: their edits
  show as diffs you can comment on, the comments go with your next message, and
  their permission prompts are answered in the page. A plan comes up for
  approval with its lines open to comments. A message starting with `!` runs
  in your shell, as in the terminal, and the agent is sent what it printed.
  A reply can show a picture, video, PDF or a web page the agent made, live
  in place.
- **Terminal** - shells in the folder, listed with what each is running and
  where. Ctrl+` brings it up from anywhere, and back. The shells are dv's, not
  the page's: a reload, or the page on another device, finds them as they
  were, and they end when closed, on `exit`, or when dv stops. A terminal on
  a tmux session attaches to it again when dv next opens the folder, the
  sidebar lists the sessions none shows, to open one, and what tmux or another
  program copies reaches the browser's clipboard. On a phone, a row of keys
  holds Esc, Tab, Ctrl, Alt and the arrows, a finger scrolls, pinches and picks
  text to copy or ask a session about, and a terminal can tell you when its
  command finishes. Not on Windows yet.

Run `dv` in a git repository and it prints a URL. Comments are kept in a file
inside the repository that git never sees. Outside git, the same page opens on
the folder's files, without the diff.

```
$ cd ~/code/my-project
$ dv

  my-project — reviewing /home/you/code/my-project
  http://127.0.0.1:41207
  comments → /home/you/code/my-project/.dv/comments.json

  ctrl-c to stop
```

`dv hub` serves many folders from one address instead, with a page to add
folders, clone repositories and make worktrees - see [Hub](#hub).

In a folder's page, `?` lists the keyboard shortcuts.

## Screenshots

Your changes, side by side, with a comment left on the lines it is about.

![The Diff view, with a comment on a changed line](docs/diff.png)

Claude Code beside the code: what it ran folded away, the edit it made as a
diff to read and comment on, and how long each turn took. Down the side, the
sessions of both agents - working, waiting on you, or done.

![The Agent view, with Claude's edit shown as a diff](docs/agent.png)

A plan comes up as the document it is, its steps open to comments that go with
your answer.

![A plan up for approval, rendered, with comments on its steps](docs/plan.png)

`dv hub` holds many folders on one address, each saying what it is doing.

![The hub's folder list](docs/hub.png)

## Install

```
curl -fsSL https://raw.githubusercontent.com/priyanshu-shubham/dv/main/install.sh | sh
```

That fetches the latest release for your machine — Linux or macOS, x86-64 or
ARM — checks it against the release's checksums, and puts `dv` in
`~/.local/bin`. `DV_VERSION=v0.2.0` pins a release and `DV_INSTALL_DIR` picks
another directory. On Windows, take the zip from the
[releases page](https://github.com/priyanshu-shubham/dv/releases).

dv needs `git` for the diff, and the `claude` CLI on your PATH for the Agent
view; the `codex` CLI, signed in with ChatGPT, adds its models. `rg` is used for text search when present, with a built-in scanner as the
fallback.

To build it yourself: `make install`, with Go 1.24+, Node and pnpm.

A running dv picks up a newly installed one with Settings → Restart, or
`curl -X POST -H 'Content-Type: application/json' <dv's address>/api/restart`.

## Hub

```
$ dv hub

  dv hub — 3 folders
  http://127.0.0.1:41000

  ctrl-c to stop
```

`dv hub` is one dv for many folders on one port: each folder's page is at
`/<name>/`, so a single address - or a single tunnel to a phone - reaches all of
them. `dv` in a folder a hub is serving prints the hub's address for it and
exits, and `dv hub` with a hub already on the port opens that one. An agent
that finishes, or wants an answer, is told of wherever you are: on another
folder's page or on the hub's own, named by its folder.

- `-host 0.0.0.0` reaches the hub from other devices on your network, where
  **anyone who can reach the port can add folders, clone, run Claude in them,
  and open a shell**.
  Over plain http from another device, browsers allow neither desktop
  notifications nor pasting a copied image; a tunnel with https gives both.
- Clones use your own git credentials and never stop to ask for a password or a
  host key, so one that needs either fails and says why.
- A Claude Code session in a cloned repository uses that repository's own
  settings and hooks, so clone what you trust.
- Worktree hooks are kept in the hub, never committed to the repository.
- A repository's worktrees know each other. The branch menu lists the other
  worktrees and opens one's page, adding it to the hub if need be; Go to
  folder lists them first, by branch; and the Agent view shows their sessions
  under Worktrees, apart from other folders'. **Finish…** in a worktree's
  branch menu merges its branch into what the main checkout has (a conflict
  is undone), runs the teardown hook, deletes the worktree and, if asked, its
  merged branch, listing the commits it would merge.
- **Task** starts a one-off task in a new folder of its own - a fresh git
  repository in dv's data folder (`~/.local/share/dv/tasks` on Linux) - and
  opens it on the Agent view. Closing the task stops its sessions and deletes
  the folder with everything in it.

## Import Jira issues into the board

Open a Git repository’s main checkout in the hub, choose **Board → Import from Jira**,
and click **Preview issues**. The server uses the account signed in with
`acli jira auth login`. A blank site uses that account’s site. To use a different
signed-in site, run `acli jira auth switch` before previewing.

The default search lists open issues assigned to you. Enter a project key to
narrow it, or supply a full JQL query to replace the default search. A successful
preview saves these settings on this repository’s board and shows up to 100 matches.
Select issues and click **Import to Inbox**. A newly imported ticket uses its Jira
issue key (for example, `SEAM-380`) as its DV ID and keeps the Jira link,
summary, and description. New local tickets use a separate sequence such as `SEAM-L1`, leaving
`SEAM-1` available for Jira. Splits and plan slices share a counter per parent
(`SEAM-380.1`, `SEAM-380.2`, `SEAM-380.2.1` for a nested part). Deleting
a part does not release its number. Existing IDs are unchanged.
The preview flags keys already used by a different ticket on this board.

Repeat imports recognize issues by Jira site and immutable issue ID, even after
a Jira project move or DV archive. Tickets imported with an earlier version of
DV retain their original IDs and worktree paths. Importing only reads Jira.

## GitHub access on the board

Choose a **Base branch** on a new ticket or an unstarted Inbox ticket.
DV uses the selected branch on origin for the worktree, agent instructions,
review diff and pull request. Leave it on the default branch to follow the
repository setting when work starts.

Before opening a PR, confirm the source and base and check the commit and
file counts. You can change the base here. If the new target lacks history
from the original base, **Rebase locally and review** replays the ticket's
commits without publishing. Check the new diff and open the PR again.
Canceling the preview leaves the ticket and branch unchanged.

Drag a ticket from **Your review** into **GitHub** or choose **Open pull request**
to publish without approving a merge. The GitHub column tracks the base,
checks, review decision and merge blockers. Existing published tickets in
Your review appear there too. **Approve** still means merge when checks and
GitHub rules allow. An unapproved PR stays open until you act or merge it
elsewhere. A closed PR stays visible until reopened or archived.

Open a published ticket to see individual checks with links to their runs,
change requests and the first comment of each unresolved review thread.
**Fix CI** and **Address feedback** explicitly send work back to Build.
Cancel an outstanding merge approval before acting. **Rebase** rewrites the
branch against the live PR base, while **Merge base into branch** preserves
its history. DV checks the branch and working tree, tries the update in a
temporary worktree, and pushes only against the expected remote commit.
A changed branch returns to Your review without starting a new agent.

DV uses `gh` for pull requests and Git for fetching commits and pushing ticket
branches. If GitHub rejects the SSH key on a fetch or push, DV retries over
HTTPS using the account signed in to `gh`. The retry uses command-local Git
settings. Your checkout keeps its configured SSH remote.

Run `gh auth status --hostname github.com` as the user who starts the hub to
check the active account. It needs read access to fetch the repository and
write access to publish a ticket branch.

## Stacked pull requests

In **Base branch**, choose a parent under **Stack on a pull request**. The
parent needs an open PR on this board. Starting the child uses the published
parent branch and pins that commit for the diff and agent reviews. Opening
the child PR targets the parent branch. Unlike **Waits for**, this lets
you start work immediately.

Open a ticket to see its PR stack and jump between levels. When the parent
changes, use **Restack** in Your review or GitHub. DV replays the child
commits above the saved base. An unpublished child stays local. A published
child pushes with a lease. Merge the bottom PR first, then use **Restack
and retarget** on its direct children to move them to the merged PR's base.
Repeat up the stack, one ticket per confirmation. DV disables merge approval
for a stacked child until retargeted. If GitHub rejects a retarget after a
push, the ticket retains the stack link so you can retry.

## Explore a project

Open **Explore** in a Git project. **Quick Ask** defaults to local `main` when
available. Use the branch and checkpoint pickers above the question to
select a local commit, including between turns. Choose the model and effort
below the question. Sending starts a restricted Claude Code session on a
temporary Git archive. File access is limited to Read, Grep and Glob.
Use a current Claude Code CLI with `--restricted` and `--safe-mode` support. Claude receives the prompt and any source it reads.
Uncommitted edits, symlinks, submodule contents and export-ignored files
are outside the snapshot. Reload to check for new commits, then explicitly
select the new commit to move a thread forward. Earlier answers keep their
branch and commit references. DV never fetches or switches branches for Quick Ask.

Explore shows live tool activity and any clarification questions in the
conversation. You can answer there or stop the turn. Only AskUserQuestion
can prompt you. Other permission requests are denied. Tool activity is
temporary and excludes file contents, edits and raw tool output.

Explore streams the reply and keeps one session available per project
server for up to ten idle minutes. A follow-up in the same context reuses
it. Switching threads, snapshots, model or effort starts a fresh session
on the next send with up to 12 prior exchanges from that thread. Stopping a
turn discards its partial reply. Only completed turns enter Explore history.

Create an **Investigation** or move a conversation into one. Threads can
use different branches. Each turn includes the latest answer from sibling
threads and saved documents within context limits.
Select **Save finding** to review an answer before keeping it. **Documents**
supports Markdown, Mermaid previews and restoring earlier revisions as drafts.
DV keeps conversation history and saved documents under the shared Git
directory in `dv/explore`. Treat this directory as private project data.

Choose **Experiment from this commit** to create a separate branch and
checkout under `.dv/experiments` in the main checkout. **Edit prototype**
allows Claude to edit files in that checkout. Open its terminal to run code
or benchmarks yourself. The worktree isolates Git changes. Commands you run
still have your normal host permissions. **Record results** prepares a draft.
**Retire checkout** removes a clean checkout while retaining the branch.

**Outcome** can record a conclusion without any delivery work. Linking a Jira
reference uses `acli` to read the issue summary. An explicit delivery handoff
copies the selected design revision to a new or unstarted Inbox ticket in the
main checkout. Scope and Plan can read this copy when you move the ticket.
No research conversation or experimental code is copied into the ticket.

From a saved document, open **Export or publish**. Review the raw Markdown,
especially for sensitive content. Download it or launch an interactive Claude
Code session with just that design staged in a temporary folder. Creating a
private Artifact requires a signed-in account with Artifacts enabled. Choose
sharing permissions in Claude and paste the resulting link against the right
revision in Explore. There is no background publishing or synchronization.

## Dictation

Use the microphone in Explore, the Markdown editor, the agent composer or
a new ticket description. Browsers require HTTPS or localhost and microphone
permission. **Stop & transcribe** inserts editable text into the draft.
Recordings stop after five minutes. Cancel with ×. Sending or saving the
draft is a separate action.

Audio goes to the DV host for local transcription. Install whisper.cpp and
a compatible model on that host. The defaults match shadow-cube-bridge.

| Environment variable | Default |
| --- | --- |
| `WHISPER_BIN` | `whisper-cli` on PATH |
| `WHISPER_MODEL` | `~/.cache/whisper.cpp/ggml-large-v3-turbo-q5_0.bin` |
| `WHISPER_LANGUAGE` | `en` |

The browser converts audio to 16 kHz mono. DV removes its temporary WAV
after the transcription attempt. It does not upload audio to a cloud service.

## Project prompts and skills

Use **Settings → Prompts & skills** to edit the shared system prompt or a
role-specific prompt directly. Each save adds a project revision. Load an
older edit and save again to restore it. Local overrides survive GitHub imports.
**Use default** clears the override. DV retains its required workflow rules.

In the main checkout’s **Settings → Prompts & skills**, enter a GitHub repository,
an optional folder, and an optional branch, tag, or commit. A blank ref follows
the default branch. Private repositories use the server’s `GITHUB_PAT` or the
account signed in with `gh auth login`.

Place `system.md` in the source folder for shared instructions. The optional
role files are `scope.md`, `plan.md`, `plan-review.md`, `build.md`, and
`review.md`. Put skills and their supporting files under `skills/`.

**Preview changes** shows the resolved commit and files added, modified or
removed. Expand a changed file for a text excerpt. Choose **Prompts**, **Skills**,
or both and click **Apply selection**. Each selected group replaces its saved
copy. The board keeps the files and their origin under its shared Git data
directory, available across restarts and worktrees.

When a ticket starts its first board session, dv pins the saved prompts and
skills for that ticket. Scope, Plan, Plan review, Build and Review each get
`system.md` and their matching role file alongside dv’s board instructions.
All reviewers, including reviewers assigned a single focus, use `review.md`.
Missing files are skipped. Every role can read the shared skills and their
supporting files. Claude Code also loads them as the `dv-project` skill plugin.

Ticket details show the pinned Git commits. Refreshing the project library
applies to tickets whose first role starts after the refresh. Split tickets
and plan slices inherit their parent’s pin. Existing sessions created before
this feature pin the library the next time a board role starts or resumes.

## Ticket milestones in Discord

Start the hub with the same bot settings as shadow-cube-bridge. If its checkout
is next to dvp, run this from dvp:

```sh
DV_DISCORD_ENV_FILE=../shadow-cube-bridge/.env ./dv hub
```

DV reads `DISCORD_TOKEN` and the optional `DISCORD_GUILD_ID` from that file.
Environment variables take precedence. Set the guild ID to restrict the picker
and delivery to one Discord server.

Open a ticket in the main checkout’s board and choose **Discord milestones →
Choose channel**. Select a server and text or announcement channel, then
**Start broadcasting**. The bot needs **View Channel** and **Send Messages**.
DV posts a confirmation with the ticket ID, title and current stage. Later posts
cover stage moves, approvals requested, reviews, splits, pull requests, CI,
problems, and archiving or restoring. Each ticket has its own destination.

**Manage** lets you change the channel or stop broadcasting. Either action
discards pending updates for the old channel. While the hub has the project
open, it retries delayed deliveries in order and shows errors on the ticket.
Pending milestones survive a restart.

## Flags

```
-C <dir>      repository to review (default: the current directory)
-port <n>     port to listen on (default: one derived from the repository's path,
              in 41100-41999, so each repository keeps its own URL)
-host <addr>  address to bind (default: 127.0.0.1)
-no-open      don't open a browser
-version      print the version
```

`dv hub` takes `-port` (default 41000), `-host` and `-no-open`.

`dv reset` deletes the review — every comment and viewed mark — after asking.
`-y` skips the question, and is needed when stdin is not a terminal.

`dv comment <file>[:line[-end]] "message"` adds a comment to the review, the
same as leaving one in the page. It's meant for agents: an action can ask
Claude or Codex to review the diff and leave each finding as a comment. It
works whether or not dv is running, and the page shows new comments as they
arrive. Without a line the comment is on the whole file; without a message
it reads one from stdin; `-old` is for a line the change removed. See
`dv comment -h`.

`dv note "title"` adds a note to the repository's notes, the list beside the
comments (the header's comments button, then **Notes**) for what is to be
done later. A note has a status (open, doing, done), a priority and labels,
and every worktree of the repository shares the list. The first line of the
message is the title and the rest is Markdown under it; `-p high|medium|low`
sets the priority and `-l a,b` the labels. From the page a note can be sent
to a session's message box. See `dv note -h`.

Beside them, **Pad** is a scratch pad of your own: free text, saved as you
type, and the same in every folder and on every device. The header's pad
button or Alt+P opens it from anywhere, the message box too, and Alt+P again
goes back to where you were; on a phone, a session's bar has a button for it.

## What dv keeps, and where

In the repository, in `.dv/` at its root:

- `comments.json` — the comments
- `viewed.json` — files marked viewed, per comparison
- `prefs.json` — the file filters, unsent messages to Claude and what is added
  to them, half-answered questions
- `agent.json` — the sessions open in dv, rewinds not yet sent, where you changed a session's permission mode, and the model and effort
  picked for each Claude session
- `server.json` — the address of the dv running here

On first run dv adds `/.dv/` to `.git/info/exclude`, so none of it shows in
`git status` or gets committed, and your `.gitignore` stays untouched. Outside
git there is nothing to add it to, so ignore `.dv/` yourself.

The notes are the repository's, not a worktree's, so they live in `.git/dv/`
(the main checkout's, which its worktrees share) as `notes.json`; outside git,
in `.dv/`.

In your config folder (`~/.config/dv` on Linux): `prefs.json`, the settings that
follow you to every repository and device - theme, code colours, sidebar side,
context, Markdown previews, whether added-to sessions start temporary, the pad - and
`hub.json`, the hub's folders. What suits one
screen - split or unified, wrapping, panel widths, desktop notifications - stays
in the browser.

The comments file is meant to be handed to an agent along with "address these":

```json
{
  "format": 1,
  "repo": "my-project",
  "threads": [
    {
      "id": "t_9f2c...",
      "file": "internal/server/handlers.go",
      "side": "new",
      "startLine": 88,
      "endLine": 91,
      "quote": ["\tif err != nil {", "\t\treturn err", "\t}"],
      "scope": "Uncommitted",
      "baseSha": "fa4ae86",
      "resolved": false,
      "comments": [{ "id": "c_1a...", "author": "you", "body": "this swallows the cause" }]
    }
  ]
}
```

`quote` holds the lines the thread was attached to, so a comment can still be
found after the code under it moves. When the text selected to write it was
less than those lines, `excerpt` holds that text.

## Rules the page applies

**Generated files** are listed but their diff is not shown until asked for. A
file counts as generated if its path says so (lock files, `vendor/`,
`node_modules/`, `*.pb.go`, `*.min.js`, `__snapshots__/` and the like), if its
first lines carry a `generated … do not edit` banner, or if `.gitattributes`
marks it `linguist-generated`, which overrules the guesses.

**Include and exclude** take comma-separated globs. A pattern without a slash
matches a file or folder name anywhere, one with a slash is anchored at the
repository root, and a folder takes everything inside it.

**Go to definition** is built into dv, from the files git tracks, with nothing
to install: Cmd+click a name on a Mac, Ctrl+click elsewhere, or double tap it
on a phone. It knows Go, JavaScript and TypeScript, Python, Rust, Ruby, Java,
Kotlin, Scala, C#, C, C++, Objective-C, PHP, shell, SQL, Protocol Buffers,
Terraform and HCL, CSS, Elixir, Lua and Swift, plus Makefile targets and
Markdown headings.

**Files in replies**: dv tells Claude that a line of `![title](path)`
shows that file in the reply - a picture, video, sound, PDF or HTML page - and
to make a page when something comes across better interactively than as text.
The path is absolute or from the folder. A page runs as part of dv, loads what
sits beside it by relative path, and reloads when the file changes. Text
selected in it quotes in a reply as the agent's own does, with the file going
along. **Show files in replies**, in Settings, stops telling them.

**Outside git**, the file listing leaves out `node_modules`, `.venv`,
`__pycache__`, `.cache` and version control's folders, and stops at 50,000
files.

## Claude Code

dv runs sessions through the `claude` CLI, with your Claude Code settings and
login; `/login` does not work from dv, so log in from a terminal. A session open
in a terminal can be read in dv but not written to, since two writers would fork
its transcript.

**Prompts from terminal sessions**, in Settings, lets sessions running in a
terminal ask for permission in dv too. It adds three hooks to
`~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR`), beside any you have. Each
runs `dv claude hook`, which does nothing when no dv is open on the session's
repository, so Claude Code behaves as always elsewhere. If dv moves, the next dv
to start points the hooks at itself. **Turn the setting off before removing
dv**, or the hooks are left running a binary that is not there.

## The model gateway

The Claude Code sessions dv starts reach the model through dv itself, at its
own address. A Claude model's requests go on to Anthropic as Claude Code sent
them, with your own login - or to the `ANTHROPIC_BASE_URL` dv was started
with. Sessions running in a terminal are not covered.

**Codex models**: with the `codex` CLI signed in with ChatGPT, the model picker
also lists its GPT models, and a session on one is answered through that
sign-in, in Claude Code's own tools and prompts. Codex's login stays Codex's:
when its token is about to run out, dv has `codex app-server` refresh it. dv
tells Claude Code each model's real context window, and shows no cost for them.
In auto mode, where Anthropic would judge a Claude model's actions, a Codex
model judges a Codex model's, so nothing from those sessions goes to Anthropic;
an action it can't judge is left to you. **Edit the list…** in the picker hides
models you don't use and puts the rest in the order you drag them into.

An action can also run its prompt with the Codex CLI itself (`codex exec`), in
a sandbox the action picks; its output shows under Actions.

**Masked secrets** are sealed on this computer. Wherever one turns up in what a
session sends - a file read, a command's output, your message - the model is
sent `[[dv-secret:NAME]]` in its place, and the real value is put back in what
it writes, so a command it runs still works. The page shows each as a chip with
a glimpse of the value; hover one to see it, copy it or change it. Add one from
**+** in the message box, **Mask** on selected text, or Settings › Secrets, and
use one in a message with `#NAME`. The values in an open folder's `.env` files
are masked as they stand, but for plain words such as `development`. Text that
looks like a secret - a key's shape, a long random token - and isn't masked
holds the request while dv asks whether to mask it or send it as is. It is
asked as the session's permission prompts are, so it shows in the session, in
Needs you and as a notification, with where it is - the file read, the
command - and the line around it; each is asked about once, and one left
unanswered for five minutes is masked. A session
can be left out of the asking from **+** in its message box. Both are on by
default, and what was sent as is or left out can be undone, in Settings ›
Secrets.

## License

MIT — see [LICENSE](LICENSE). The UI ships JetBrains Mono, under the SIL Open
Font License 1.1.
