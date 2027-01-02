---
name: remote-arc-design
description: Remote Arc's design system and the rules every UI change follows - the Dashboard and workspace, Arc, Agent Orchestration, the public website and pricing, sign-in and pairing pages, the phone app, the desktop app and the Chrome extension. Use this whenever you add or change a page, component, style, icon, screenshot or interface text, in English or Chinese, even a small one. For a brand-new marketing page where the user explicitly asks for a fresh look, the frontend-design skill may lead the layout, but the brand, tokens and copy rules here still apply.
---

# Remote Arc design

Remote Arc already has a settled look. The signed-in product is quiet graphite
on warm paper grey in light mode, or neutral grey in dark mode. The website is always dark, in the
same neutral greys, with the brand's sky as its one bright note. Both set all
of their text in Rack, our own face drawn from Geist.
Real product screenshots stand in for illustration. Every UI change should
make the product read as one thing, so fit this system instead of inventing a
palette, typeface or layout for a page. Spend the effort on hierarchy, clarity
and words.

The code on master is the source of truth. Read the token file for your
surface before writing CSS, and use its variables rather than copying hex
values from here. `references/tokens.md` lists the current values when you need
to judge a design.

## 1. Find your surface

| Surface                                    | Tokens and source                                                                           | Theme                                                        | Font                     |
| ------------------------------------------ | ------------------------------------------------------------------------------------------- | ------------------------------------------------------------ | ------------------------ |
| Dashboard, Arc, Agent Orchestration, admin | `--dash-*` in `apps/ui/src/styles/workspace-design.css`; light from `theme/light-palette.css`, dark from `theme/dark-palette.css` | Dark by default, light or system by choice, four levels of each | Rack (`--font-product`)  |
| Website, pricing, docs, releases, trust    | `--site-*` in `styles/marketing/marketing-design.css` and `marketing/home/`                 | Always dark                                                  | Rack                     |
| Sign-in, pairing, OAuth consent            | The product's neutral tokens (`styles/auth/`)                                               | Follows the product                                          | Rack                     |
| Pages outside the Dashboard (`/secret/`)   | The product's neutral tokens on a `workspaceSurface` root                                   | Follows the product                                          | Rack                     |
| Chrome extension popup                     | Website dark tokens in `apps/browser-extension/popup.css`                                   | Dark only                                                    | Inter                    |
| Phone app                                  | `apps/mobile/src/theme/palette.ts`                                                          | Follows the system                                           | System font              |
| Desktop app                                | `apps/desktop/src/styles.css`, components in `styles/kit.css`                               | Follows the system or Settings                               | System font              |

A page of the product that stands outside the Dashboard's frame (sign-in,
pairing, consent, the page an AI links to for a secret) gets the product's
neutral greys only when its path is in the product list in both
`apps/ui/index.html` and `app/theme.tsx`, and its root carries
`workspaceSurface` (the `--dash-*` tokens). Miss either and it falls back to
the old navy and teal: check a new page on a host other than the Dashboard's.

Rules that cut across all of them are in `docs/dashboard-design.md` (reading
scale, dark levels, the switch, empty states). The designs the owner has
approved, with what was turned down and why, are in `docs/design/`: look there
before you change a page, and save a newly approved design there in the same
pull request as its code. Do not take colours from
`styles/dashboard/dashboard.css` (an old teal palette that
`workspace-design.css` overrides), from anything in `styles/legacy/`, or from
the old black-gold and navy themes.

## 2. Brand

- **Logo.** The blue arc in `apps/ui/public/remote-arc.svg` (`#38bdf8` to
  `#7dd3fc`), next to the word RemoteArc set in the "Arc Wordmark" face (Rack
  Rounded at 560, `scripts/build-rack-rounded-font.py`), which has only that
  word's letters: set nothing else in it. On the web, render
  it with `Brand` (`components/public-layout.tsx`; pass `href` for another
  destination), never by setting the name beside the mark yourself:
  `tests/site/brand-lockup.spec.ts` fails on a page that does. Outside the web
  app each surface draws its own copy, so a change to the logo updates every
  one: the Relay's sign-in pages (`apps/relay/src/auth/auth-page.ts`), the
  page shell before the app loads (`site/marketing-shell.ts`), the status page
  (`uptime/status-style.ts`), the desktop app (`styles/shell.css`), the Chrome
  extension (`popup.css` and its own font file) and the emails
  (`email-layout.ts`; `docs/design/emails/` has their rules): the mark is a transparent image, redrawn by `pnpm --filter
  @remotearc/ui email-art`, and the name is bold text, because mail clients do
  not load the wordmark face and turn text, but not images, over in dark mode.
  The phone app sets the name in the system font too. The pictures that a shared
  link shows (`scripts/social-preview.mjs`, `scripts/social-pages.mjs`) take the
  whole `Brand` from the page they picture: its rules hold only inside its own
  element, so its contents alone lose the mark's size and the name's face
  (`tests/site/social-card.spec.ts`). Never redraw,
  recolour, outline, crop or animate the mark, and never
  set the name in another face anywhere else. The one place the mark moves is the loading
  animation, `ArcLoading` (`components/arc-loading.tsx`, and its copy in the
  desktop app): it draws the mark's own paths in its own colours, the bridge
  from the left end, the return arc back, then the whole mark, and with
  reduced motion it is the mark, still. Show every loading state with it
  rather than "Loading…" text or another spinner, and never draw the logo
  file (`remote-arc.svg`, or the app icon's tile) as a loader. Light may
  run toward the mark without moving it: in the home hero's flow
  (`home-hero-product.tsx`) a light runs along the line from your AI to the
  mark and on to your computers and apps, and the mark stands still. The
  mark never lifts, bounces or scales.
- **Connect's mark.** Connect is a blue circle (your AI) behind a pane of
  frosted glass (your computer): `apps/ui/public/connect-logo.svg`, shown with
  `ConnectMark` (`components/connect-mark.tsx`) where the product stands beside
  Arc's mark, such as the workspace menu. Menu items, buttons and small sizes
  use the `connect` line icon, the same circle and square linked together. The
  `link` icon is for web addresses and file links only.
- **Arc's mark.** RemoteArc, the company, is the arc above. Arc, the agent, is
  a piece of sky-blue jelly with two eyes: one drawing and one movement for the
  Dashboard, the desktop app and the phone app
  (`packages/app-client/src/arc-jelly.ts`). Where it moves, show it with
  `ArcJelly` (`components/arc-jelly.tsx`; the phone app's is `FromArcMark`);
  where it stands still, use `ArcFace` in the Dashboard, which shows the colour
  and skin its person chose (`docs/design/arc-looks/README.md`), and `/arc.svg`
  on the website, in emails and wherever others see it. Flat, with no shine,
  shadow or tile behind it, and no outline but the thin edge of a jelly as dark
  or as light as the page. The desktop sidebar draws it as a line icon like its
  neighbours (`docs/design/from-arc/README.md`). While Arc works, its walking
  mark and one line of words are all there is, and nothing else moves
  (`docs/design/arc-working-line/README.md`). Its answer is the page's own text,
  with no box around it, and the charts and diagrams in it are drawn by our code
  from what Arc says is in them (`docs/design/arc-chat/README.md`).
- **Name.** Write **RemoteArc** as one word everywhere: titles, metadata,
  store listings, the wordmark, interface text, docs and the copyright line.
  Keep "Remote Arc" only where text names what another program shows today
  (the Slack bot) until that app is renamed, for the desktop app's file and
  folder (`docs/desktop-app.md`, "The name macOS and Windows show"), and in
  past release notes. Products are named Remote MCP,
  Agent Orchestration, Arc, Live Desktop and RemoteArc Browser.
- **Sky** (`#0284c7` on light, `#38bdf8` / `#7dd3fc` on dark) is the brand
  colour. Use it for links, focus, selection and small highlights, not for big
  fills or every button.
- **The website wears the Dashboard's greys.** Its `--site-*` tokens read
  `--ra-dark-*` from `styles/theme/dark-palette.css`, so the site and the
  product are one neutral grey. Sky is its only brand colour: the hero arc,
  the footer's arc over the RemoteArc name, the logo, status and active
  states, and the recommended plan. No violet, and no gradient text, borders
  or badges.
- **Product tags** on plan cards (Connect, Agent Orchestration, Arc) are
  `--site-muted` text. The name tells the products apart, not a colour.
- **Third-party marks** (Claude, ChatGPT, Gemini, apps, operating systems) keep
  their own colours on a neutral tile. Use the files in `apps/ui/public/`
  (`ai-*.svg`, `app-brands/`, `platform-brands/`, `SystemLogo`).

## 3. Colour

- In the signed-in product, colour comes from `--dash-*` only. Dark mode is
  neutral grey with equal R, G and B, never warm or blue-tinted. Light mode is
  warm paper grey, softer than white, in four tones (`--ra-light-*`); cards sit
  a step lighter than the canvas. Feature stylesheets read `--dash-*`,
  `--ra-light-*` or `--ra-dark-*` and contain no hex values for page greys.
- The primary action is flat near-black with white text on light, and flat
  near-white with dark text on dark. `components/button.tsx` draws it: no page
  colours a button itself.
- Status colours mean status only: the `--ra-status-*` variables in
  `styles/components/tokens.css`. Colour sits on the mark, never on a tinted
  area or a title. Say the state in words as well; colour alone is never the
  message.
- Blue says that something is chosen, open or pointed at, and everything else stays
  quiet (the owner, 23 December 2026): the `--ra-accent-*` variables in
  `styles/components/tokens.css`, for words and icons, an edge, a solid block and
  what is written on it, and the ground of a row. No page writes these colours
  itself, and the main button stays white or near-black.
- The one switch (`Switch` in `components/switch.tsx`, `RaSwitch` on the phone) is
  blue when it is on: `#1683b1` on light, `#38bdf8` on dark. Never
  write its markup or restyle it in a page. When a change is saved as it is
  pressed, return the promise from `onChange`: the switch then shows that it is
  saving, and goes back if it was not saved. Say why beside it
  (`docs/design/switch/README.md`).
- A dropdown is `SelectField` in `components/select-field.tsx`, never a `<select>`:
  its list is ours, names are shown in full, and an answer that cannot be chosen
  says why (`docs/design/dropdown/README.md`). A day is `DateField` and a time of
  day `TimeField` (`docs/design/date-time/README.md`), never the browser's own.
  What a control opens over the page uses `FloatingPanel` or `useFloatingPanel`;
  do not write another one.
- A box to type in is `TextField` or `TextAreaField` in `components/field.tsx`. In a
  form, one with a line of its own has its `label` inside the box, and a dropdown
  beside it is `labelled`: write no line of labels over the boxes. Search boxes and
  small boxes in a row keep none (`docs/design/fields/README.md`, which also lists
  the forms still to change). A long list to tick is `MultiSelectField`. A file is chosen
  with `FileDrop` (`docs/design/files/README.md`).
- A dialog is `Dialog` in `components/dialog.tsx`, in one of its three sizes. It
  brings the focus, Escape, the phone's Back and the still page behind with it; do
  not write another shell (`docs/design/dialog/README.md`).
- Secondary text keeps 4.5:1 contrast on every surface it sits on, at every dark
  level. `apps/ui/scripts/dashboard-contrast-browser-test.mjs` checks the
  tokens; check any new pair yourself.

## 4. Type

- **One face, Rack**, for the website, the Dashboard, Arc, checkout, admin and
  the sign-in and status pages (owner, 2026-12-24): Geist drawn 5% wider and a
  little heavier, built by `scripts/build-rack-font.py` (rerun it to change
  the face, never edit the files). `styles/product-typography.css` loads it and
  sets `--font-product`; write `var(--font-product)`, never a family's name.
  Outside that stylesheet (the Relay's own pages, Stripe's fields) it comes from
  `packages/protocol/src/product-face.ts`. A symbol our text uses and Rack lacks
  is added by building the font again, not by loading another.
- **Tracking:** Rack is drawn close. In the product a title or a big figure
  (22px and up) takes `var(--title-tracking)` and a smaller heading
  `var(--heading-tracking)`; more than that makes "tt" and "ll" touch. Text
  takes none.
- **Figures:** `tabular-nums` only where numbers stand under each other (a
  table, a bill) or change while you look (a timer). Rack's fixed-width "1" has
  a foot, which looks wrong in a big number, a price, a count or a badge.
- **Website titles** keep the weights and tracking in `page-title.css`; Chinese
  titles are 700, so they take the system's bold Chinese face.
- **Everywhere:** Chinese falls back to PingFang SC and Microsoft YaHei. Do
  not add another face, or a monospace for labels. Rack Rounded appears only
  in the wordmark; `index.html` preloads it.
- **Phone and desktop apps:** the system font. Do not load Rack there.
- **Monospace** (`ui-monospace`, Menlo) only for real code, commands, paths,
  IDs and tool output, marked up as `code` or `pre`. On the website
  `tests/site/routes.spec.ts` finds any other word set in it.
- **Scale:** follow `references/tokens.md`. Product page titles are 30px/600
  with tight tracking. Body and inputs are 16px. Secondary text is 14px, tags
  12-13px. In the product, keep weights between 400 and 600.
- **Website headings** come from shared sizes in
  `styles/marketing/page-title.css`: the page title (each page's hero `h1`, and
  the closing call to action), the section title (each section's `h2`) and the
  home page's larger centred section headline, which stays as big as the hero.
  Add a new heading to the matching list instead of sizing it yourself, and do
  not shrink the home headlines to the section title. A page's first line stands
  `--site-page-top` under the navigation, from the same file, so that nothing
  jumps from page to page (`docs/design/website/README.md`).
- **Website section headlines** go through `SectionTitle`: a headline of two
  sentences shows the second in muted grey (`.sectionTitleRest`), as on Linear.
  This white-and-grey pair is the site's chosen look. Keep it, and do not swap
  it for a colour, italic or gradient.
- Negative tracking belongs only on large headings. Chinese headings get
  near-zero tracking (`-0.01em`), because square characters touch otherwise.
- Keep body text under about 75 characters per line, with line-height 1.5-1.7.
  Use `text-wrap: balance` on headings that may wrap on phones.
- A centred section headline stays on one line when it fits: give it the
  section's width, not a narrow `em` or pixel cap, and let only the paragraph
  under it keep a reading width. It wraps, balanced, only when it is too long.

## 5. Layout and components

Reuse before you build. Look for an existing component or class on a
neighbouring page first.

- **Product page header:** a small muted label naming the workspace, a 30px
  title, a one-sentence lead in muted 16px, then a bottom border. Copy an
  existing page header (`.pageHeader`).
- **Lists:** rows inside one bordered group, expanding to show detail (the
  Carbon data-table pattern). Rows become cards only on phones. Do not cut
  every piece of content into its own identical card.
- **Depth:** separate surfaces with 1px borders (`--dash-line`,
  `--site-line`), not shadows. Shadows are for floating layers only: menus,
  dialogs, the dark primary glow.
- **Radius** follows the level of the thing: small controls 5-7px, inputs
  6-8px, cards and panels 10-12px, website stages 20-24px. A button's come with the
  component; a control beside it uses `--ra-control-radius-*`. Match the neighbour instead of picking a
  new number.
- **Phone app:** sizes come from `apps/mobile/src/theme/metrics.ts` (radius
  16 for cards and grouped lists, 12 for buttons, fields and segmented bars,
  the 44pt touch size, spacing and iOS text styles), never a literal. A piece
  of content is a `Card`, rows of one kind a `Group`, a choice of a few a
  `Segmented`, and a decision with more than two answers a `Sheet`. Give
  touch feedback through `lib/haptics.ts` only where something changed or was
  decided (a switch, a segment, sending, allowing or refusing).
  It should read as a native iPhone app: iOS's own neutral greys
  (`palette.ts`: the grouped background, white or `#1c1c1e` surfaces with no
  outline, the system's secondary text and separators), settings rows with
  iOS Settings' coloured icon tiles and 17pt regular titles (`Row`), section
  headings in sentence case as iOS 26 sets them, and colour only where it
  means something (a state's dot, a problem). The RemoteArc mark and its
  loading animation are drawn from the mark's own arcs (`arc-mark.ts`,
  `BrandLogo`, `ArcLoading`), never a picture of the logo; a page or list
  that is loading shows `ArcLoading`, and a spinner stays only inside a
  button or row that is busy.
- **Buttons:** one button for the whole web product, chosen by the owner
  (23 December 2026): `Button`, `ButtonLink` and `IconButton` in
  `components/button.tsx`, drawn by `styles/components/button.css`. Flat, with
  no edge, gradient, shadow or glow. Every button has one small corner, 8px and
  6px on a small one, on the page, in a card and in a dialog, with words or with
  only an icon. A field, a dropdown and a filter beside it have 6px, the list
  that opens 8px and a row in it 5px (`--ra-control-radius-*`). The public
  website's are rounder, in step with their height, and its quieter one keeps a
  hairline (`website-controls.css`, `docs/design/website/README.md`).
  - Six kinds: `primary`; `secondary`, a quiet grey ground; `quiet`, no ground;
    `danger`, the same grey with red words, which asks first; `destroy`, solid
    red, only for the last press in the dialog that asks; and `go`, words and a
    thin arrow, for what leads somewhere else ("See all"). A screen for one
    thing at a time (sign-in, a second step, checkout, a dialog) has one
    `primary` at most. Cards that each wait for an answer, as on Security, have
    one each at most. Rows of a list and ordinary settings cards have none. A
    button and a title say what the step does, without jargon such as "passkey". Three heights: `large` 46px for checkout and a
    page that is one decision, `medium` 36px for pages and dialogs, `small`
    28px inside rows and cards.
  - `upgrade` puts a thin up arrow after the text of a button that leads to a
    bigger plan, and only there.
  - `busy` shows the ring on the button that was pressed, which keeps the
    focus; the others beside it are `disabled` (`hooks/use-working.ts`).
  - `wideOnPhone` is for the answers of a card or a dialog: on a phone they
    fill the row, or share it, at the large height. Beside a field, a button is
    as tall as the field.
  - A button that is only an icon is `IconButton`, with a `label`.
  - On a phone it still takes a 44px tap, past its drawn edge. Leave 8px
    between buttons, and between a button and anything else to tap.
  - Label buttons with a verb and its object. A state (Online, Offline, Failed)
    is a dot and its word, with no fill behind them. A role (Owner), a plan
    (Pro) or a version is plain text. What cannot be pressed never gets a
    frame or a fill: beside a button it reads as one.
  - Picking one of a few is not a button. A filter or a view of two to six is
    `SegmentedControl`: no frame, a soft grey under the chosen one. An answer
    that is kept, such as a setting or monthly and yearly, takes `asSwitch`: two
    or three on one quiet ground. A long list of categories is a `SelectField`
    with counts, on the search box's line. Where a
    bar's answers do not fit, as on a phone, it becomes that dropdown by itself:
    words are never cut (only the public website's `slides`). With `panel` it
    switches a whole part of the page and works as tabs. Choices that come in groups, or of which none is needed, are `OptionChip`: the
    chosen one is grey with a brighter line, never the primary button's white.
  - A row that opens is pressed anywhere on it and shows an arrow; the word
    appears on the row that is pointed at (AI connections).
  - Admin uses the same ones. Do not draw another, and do not restyle the shared
    one: `pnpm button:check` fails.
- **Results and notices:** how something ended is told with one set of shared
  components (`docs/design/status-marks/README.md`): `ResultPanel` for a page or
  a dialog that exists to tell it, `Notice` inside a page, both with the solid
  `StatusMark` (green check, red cross, amber "!", turning ring). Confetti is
  for a trial or plan that starts, a first computer or AI, and a reward. A state
  that lasts (online, running) keeps its dot; plain information has no mark.
- **Shared components** hold no product code, words or colours
  (`docs/design/component-library.md`); `pnpm library:check` fails otherwise.
- **Icons:** the web uses its own line set, `ProductIcon`
  (`apps/ui/src/components/product-icon.tsx`: 24px grid, 1.7 stroke, round
  joins, `currentColor`, 18px by default). Draw a missing icon there in the
  same style instead of adding an icon library or emoji. Agents are
  `agents`, Arc is `arc`, Arc's friends are `friends`, Credits are `credits` and
  skills are `book`. Never the
  four-pointed star other AI products use; `pnpm star:check` finds one by its shape
  (`docs/design/icons/README.md`). The phone app names
  icons as Ionicons through `components/icon.tsx`, which draws each as its SF
  Symbol on iOS (`components/icon-symbols.ts`; map a new name there). Never
  use text characters (●, ▾, ✓) as icons. An icon inside a button or link
  must say something: `arrowUpRight` (↗) means it opens somewhere else (the
  Dashboard from the website, Admin, docs, another site) and `download` means
  it downloads. The up arrow of an `upgrade` button means a bigger plan. Do not add a
  decorative arrow.
- **Focus:** keyboard focus always shows a ring; pointer focus does not
  (`styles/components/focus-ring.css`). Write focus styles with
  `:focus-visible`, never bare `:focus`.
- **Switches:** only the one switch, with a readable name and its effect
  written next to it (`docs/dashboard-design.md`).
- **Folded away:** `Fold` (`components/fold.tsx`, `docs/design/fold/README.md`)
  for what most people do not need to see. A page that lays out its own
  `<details>` puts a `FoldArrow` at the end of the `<summary>`. No other arrow,
  plus or triangle.
- **Arc's friends:** the helpers someone gives Arc are "friends" (伙伴), never agents,
  teammates or employees, which other things here are called. English says "they" of one,
  Chinese "ta". Each has a jelly that comes from its id, so it is the same one in every
  app; blue, and wearing nothing, is Arc's own. No friend, example or picture of ours has
  the name of an AI product people know, such as Dot (`docs/design/arc-friends/README.md`).
- **Hints:** never `title=`. An icon's name is `data-hint` (`components/hints.tsx`,
  `docs/design/hints/README.md`; `IconButton` has it by itself), and it only
  repeats what is known without it, because a finger never sees it. Write a name,
  a path or a computer's name in full and let it wrap. Only a conversation's title
  may stop, after two lines, with the rest in its hint. An explanation goes on the
  page, or behind a `HelpTip`; why a button is off goes beside it.
- **A form that is not filled in** says so under each field once it is sent
  (`components/form-messages.tsx`, `docs/design/form-messages/README.md`). Write
  `required`, `type` and `pattern` as ever, and `data-missing` for what to do
  ("Enter your email"). Never turn the button off because something is missing.
- **Video:** `VideoPlayer` (`components/video-player.tsx`,
  `docs/design/video/README.md`), never `<video controls>`. A silent loop that only
  decorates stays a plain `<video>`.
- **Choosing and numbers:** `Checkbox` and `Radio` (`components/choice.tsx`,
  `docs/design/choices/README.md`), `NumberField` and `Slider`
  (`docs/design/numbers/README.md`). Never the browser's own look, and never an
  `<input>` of these kinds in a page.
- **Counts on menu items:** what waits behind an item shows as a small count
  at the far right of its row in the open side menu
  (`styles/dashboard/nav-count.css`). In the collapsed menu and the phone's
  bottom bar, which have only the icon, it floats on the icon's top-right
  corner. The longest name, its Beta mark and a count must fit on one line
  (`docs/design/side-menu/README.md`). Add an item's count in `nav-badges.ts`.
- **Pricing:** plan names, prices and features come from the catalog and
  `features/marketing/plan-copy.ts`; `/pricing` words them in
  `plan-panel-terms.ts`, the home cards in `plan-card-features.ts`. Never type
  plan terms into a component. `/pricing` opens on monthly prices, and its rules
  are in `docs/design/pricing/README.md`.
- **Where code goes:** styles in `styles/<feature>/`, never `styles.css` or
  `legacy/`; text in the locale files; state in `hooks/` (see `AGENTS.md`).

## 6. Pictures and motion

- Show the real product. The website uses screenshots from
  `apps/ui/public/product/`. A visible change to a product shown there retakes
  them with `pnpm screenshots:product` in the same change. No stock photos,
  abstract 3D shapes or decorative gradient washes.
- The canvas stays still. Motion is for answering an action (open, expand,
  confirm) and for showing real work happening (Arc thinking, a task running).
- The home page owns the site's one orchestrated entrance and scroll reveal
  (`marketing/home/home-motion.css`, ease `cubic-bezier(0.2, 0.7, 0.2, 1)`).
  Other pages do not add fade-up sections or hover lifts on every card.
- Put movement inside `@media (prefers-reduced-motion: no-preference)`, so
  people who ask for less motion get the finished state.
- **Deliberate exception:** a computer's Quick presets cards
  (`styles/dashboard/devices/device-presets.css`: Read only breathes
  green, Edit files has a blue current, Full access burns orange-red) keep their own
  colours and animation. The owner chose to keep them (2026-12-21); do not
  flatten them to the plain card style.
- **Deliberate exception:** Arc's mark walks while something in the From Arc
  row is unread, on Arc's welcome page and beside the answer Arc is working on.
  While something is unread, the one on the welcome page only looks left and
  right, as the one in the row does once everything is read. Everywhere else it
  stands still. The owner chose this (2026-12-23 and 24).
  It moves only its transform, so nothing around it is laid out or painted
  again, and with reduced motion it stands still.

## 7. Words

Words are part of the design. Each line should help someone understand or do
something.

- Name things the way people see them: computer, AI connection, task, folder,
  plan. Keep internal words out of the interface (relay, agent token, session
  row, MCP client id, D1).
- Lead with what happens. One idea per sentence. Plain verbs. No exclamation
  marks, no hype ("supercharge", "seamless", "unleash"), no warm-up sentences.
- Sentence case for headings and buttons. A button names the action and its
  object ("Connect a new AI", "Pause agent messages"), not "Submit" or "OK".
- An error says what happened and what to do, and keeps what the person
  already had. An empty state says the next step. A search with no results
  offers to clear the filters.
- Say what is kept and what is not when something stops or is removed ("Your
  Credits and saved work are kept").
- **Chinese** is written as Chinese, not translated from the English. Use
  full-width punctuation, “” around names of buttons and pages, and a space
  between Chinese and Latin words or numbers (`需要 Agent 0.9 或更新版本`).
- Every string goes in `apps/ui/src/locales/<en|zh>/*.json` with the same key
  in both, read through `tr("feature.area.key")`.
- Public pages and release notes never mention internal addresses, API paths,
  error codes, table names, abuse rules, limits or business figures.

## 8. Patterns that make a page look generated

These traits show up in AI-made pages whatever the subject, so they make
Remote Arc look like everyone else. Do not add them.

- Cream or yellow backgrounds beyond the product's own light tones
  (`--ra-light-*`), terracotta or clay accents (near `#D97757`), or a lone
  acid-green or vermilion accent on black.
- One word of a headline picked out in colour, italic or gradient.
- A label above every heading, or a label above content that already explains
  itself.
- Numbered markers (01, 02, 03) on content that is not a real sequence.
- A big number with a small caption and a gradient as the default hero.
- A "→" on every link and button, or "WORD — fragment" labels.
- Identical rounded cards with the same soft grey shadow for everything.
- Hairline newspaper columns with square corners.

The product already uses a few of these on purpose, and they stay where they
are: small uppercase labels for Dashboard page headers, the
pricing page's plan names and product tags; the
website's white-and-grey two-sentence section headlines; " · " between facts in
a Dashboard row's metadata line and in plan features. Use
those components for the same job. Do not spread the style to new places, and
do not rework the existing ones in an unrelated change.

## 9. When frontend-design leads

If the user explicitly asks for a fresh look on a new marketing page, the
frontend-design skill may set the layout and composition. Sections 2, 4, 6 and
7 still apply: the logo and name, the dark site and its tokens, Rack, real
screenshots, the motion rules and the copy rules. In the signed-in product and
the apps, this skill always leads.

## 10. Before you finish

1. Run the preview with `VITE_UI_PREVIEW=1 pnpm --filter @remotearc/ui dev`
   (synthetic data, no sign-in) and take screenshots.
2. Check light and dark (all four dark levels if you changed dark colours),
   English and Chinese, a laptop width and a 390px phone width, keyboard focus,
   and reduced motion. The website needs dark only.
3. Put the screenshot next to a neighbouring Remote Arc page. If yours looks
   like it belongs to another product, change it until it does not. Then
   remove one thing that does not help the person.
4. Review it as its designer, not only its tester (`AGENTS.md`). Right data
   and no errors is the start, not the end. Check that it follows this skill,
   looks calm beside the page, tells a newcomer at once what it is and what to
   do, sits in the best place and order, and matches the same thing on the
   Dashboard, the phone and the desktop app. Fix what fails and look again.
5. For a visible change, also: retake affected product screenshots, add or
   update a production regression check, and make the same change in the phone
   app unless the pull request says why not (`AGENTS.md`). The website, the
   Dashboard and the cloud service get no release notes.
