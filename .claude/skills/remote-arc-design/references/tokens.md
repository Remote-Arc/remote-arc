# Remote Arc design values

Copied from the source files on 2026-12-07 so you can judge a design without
opening six stylesheets. In code, always use the variable, never the hex. If a
value here differs from its source file, the source file is right: fix this
table in the same change.

## Signed-in web product (`--dash-*`)

Source: `apps/ui/src/styles/workspace-design.css`, light values from
`apps/ui/src/styles/theme/light-palette.css` (`--ra-light-*`) and dark values
from `apps/ui/src/styles/theme/dark-palette.css` (`--ra-dark-*`). Dark is the
default theme; people can switch to light or follow the system.

| Token                | Light (level 2) | Dark (level 2) | Used for                      |
| -------------------- | --------------- | -------------- | ----------------------------- |
| `--dash-text`        | `#1d1b19`       | `#ededed`      | Body and headings             |
| `--dash-muted`       | `#64605b`       | `#a3a3a3`      | Secondary text, 4.5:1 minimum |
| `--dash-line`        | `#e3dfdb`       | `#323232`      | Borders and dividers          |
| `--dash-canvas`      | `#f8f7f4`       | `#111111`      | Page background               |
| `--dash-sidebar`     | `#f2f0ed`       | `#151515`      | Sidebar                       |
| `--dash-surface`     | `#fdfdfc`       | `#1a1a1a`      | Cards, panels, inputs         |
| `--dash-subtle`      | `#f0eeea`       | `#232323`      | Hover rows, quiet fills       |
| `--dash-accent`      | `#1d1b19`       | `#ededed`      | Primary fill, focus outline   |
| `--dash-accent-soft` | `#e8e5e1`       | `#2c2c2c`      | Active navigation item        |
| `--dash-inverse`     | `#ffffff`       | `#111111`      | Text on the primary fill      |

Light tones (Settings → Appearance), canvas colour: 1 `#fcfcfb` (brightest),
2 `#f8f7f4` (default), 3 `#f4f1ee`, 4 `#eeebe6` (warm grey). Each is a warm
paper grey, hue near 34°. Dark levels, canvas colour: 1 `#0e0e0e`, 2
`#111111` (default), 3 `#161616`, 4 `#1c1c1c`; every dark level is neutral
grey, R, G and B equal. `LIGHT_LEVELS` and `DARK_LEVELS` in
`packages/protocol/src/theme-palette.ts` must match the stylesheets.

Buttons (`components/button.css`, `--ra-button-*`), the website's too:

| Kind      | Light                                            | Dark                                                |
| --------- | ------------------------------------------------ | --------------------------------------------------- |
| Primary   | `#1d1b19`, white text; hover `#000000`           | `#f6f6f7`, `#0e0e10` text; hover `#ffffff`          |
| Secondary | 7% ink fill, 12% on hover, `#1d1b19` text        | 9% white fill, 15% on hover, `#f2f2f3` text         |
| Quiet     | no fill, 7% ink fill on hover                    | no fill, `#b4b4b6` text; 7% white fill on hover     |
| Danger    | as secondary, `#a8201a` text                     | as secondary, `#ff8a82` text                        |
| Destroy   | `#bf2730`, white text                            | `#d93b41`, white text                               |
| Go        | no fill, secondary's text and a thin arrow       | the same                                            |
| Focus     | 2px `#0284c7` ring, 3px out                      | 2px `#7dd3fc` ring, 3px out                         |

Arc's glow (`arc-product-polish.css`): `--arc-glow-a` `#b99ee5` / `#79668e`,
`--arc-glow-b` `#e8bca9` / `#976f5e` (light / dark).

## Public website (`--site-*`)

Source: `apps/ui/src/styles/marketing/marketing-design.css` and
`marketing/home/*.css`. The website is always dark (`index.html` forces it);
its light tokens are unused.

| Token / value        | Dark                                                             | Used for                    |
| -------------------- | ---------------------------------------------------------------- | --------------------------- |
| `--site-ink`         | `--ra-dark-text` (`#ededed`)                                     | Text                        |
| `--site-muted`       | `--ra-dark-muted` (`#a3a3a3`)                                    | Secondary text              |
| `--site-line`        | `--ra-dark-line` (`#323232`)                                     | Borders                     |
| `--site-canvas`      | `--ra-dark-canvas` (`#111111`)                                   | Page background             |
| `--site-surface`     | `--ra-dark-surface` (`#1a1a1a`)                                  | Cards, panels               |
| `--site-subtle`      | `--ra-dark-subtle` (`#232323`)                                   | Quiet fills                 |
| `--site-sky`         | `#7dd3fc`                                                        | Focus ring                  |
| `--home-cyan`        | `#7dd3fc`                                                        | Brand sky accent            |
| `--pricing-accent`   | `#7dd3fc`                                                        | Recommended plan            |
| `--home-radius`      | `24px` (`20px` on phones)                                        | Large stages and showcases  |
| `--home-section-gap` | `clamp(88px, 11vw, 148px)`                                       | Space between home sections |
| Content width        | 1280px (`padding-inline: max(24px, calc((100vw - 1280px) / 2))`) | Every public page           |

The greys are the Dashboard's default dark depth (`styles/theme/dark-palette.css`);
the website always uses that depth. Product tags, which say which product a
line belongs to (pricing and home plan cards), are `--site-muted` text.

The Chrome extension popup and approve page use the website's dark tokens
(`apps/browser-extension/popup.css`).

## Phone app and desktop app

Sources: `apps/mobile/src/theme/palette.ts` and `apps/desktop/src/styles.css`.
These two share one palette, close to iOS, and follow the system theme.

| Role           | Light                         | Dark                      |
| -------------- | ----------------------------- | ------------------------- |
| Background     | `#f2f3f7` (desktop `#f6f7f9`) | `#050505`                 |
| Surface        | `#ffffff`                     | `#111214`                 |
| Border         | `#e3e7ee`                     | `#1f2329`                 |
| Text           | `#0b1220`                     | `#f3f5f8`                 |
| Muted          | `#5b6576`                     | `#9aa3b2`                 |
| Accent         | `#0284c7`                     | `#38bdf8`                 |
| Primary button | `#0b1220`, white text         | `#ffffff`, `#0b1220` text |
| Danger         | `#dc2626`                     | `#f87171`                 |
| Success        | `#16a34a`                     | `#4ade80`                 |
| Warning        | `#d97706`                     | `#fbbf24`                 |

## Everywhere

| What         | Value                                                                |
| ------------ | -------------------------------------------------------------------- |
| Logo mark    | `#38bdf8` → `#7dd3fc`, highlight `#f0f9ff` (`public/remote-arc.svg`) |
| Wordmark ink | `#222226` light, `#f4f4f5` dark (`--brand-ink`)                      |
| Switch "on"  | `#1683b1` light, `#38bdf8` dark (`--ra-switch-on`)                   |

## Type and size

| Element (web product)     | Size and weight                                         |
| ------------------------- | ------------------------------------------------------- |
| Page title                | 30px, 600, `-0.022em`, line-height 1.2 (23px on phones, line-height 28px) |
| Page lead under the title | 16px, line-height 1.6, muted                            |
| Body and inputs           | 16px, line-height 1.5                                   |
| Task title                | 17px                                                    |
| Section title             | 22px                                                    |
| Navigation item           | 15px, 450 (600 when active), icon 17px                  |
| Buttons                   | 46px tall (15px text), 36px (14px) or 28px (12.5px), 560 |
| Secondary text            | 14px                                                    |
| Tags, timestamps          | 12-13px                                                 |
| Small section labels      | 12px, 550-600, `0.07-0.09em`, muted                     |

Website page titles: `clamp(38px, 4vw, 59px)`, 600, `-0.035em`, line-height
1.08 (`-0.01em` in Chinese), from `marketing/page-title.css`. Website section
titles: `clamp(30px, 2.8vw, 42px)`, 600, `-0.03em`, line-height 1.14, from the
same file; the second sentence of a two-sentence headline is `--site-muted`.
Home page centred section headlines: `clamp(36px, 4.4vw, 58px)` (34px at 720px
and below), 560, `-0.048em`, line-height 1.04.

Product layout: sidebar 288px (`--sidebar-width`); main area padding
`30px clamp(24px, 3.4vw, 60px)`; content max width 1420px; at 820px and below
the sidebar becomes a phone layout with 16-18px side padding.

Radius by level: tags and small controls 5-7px, inputs 7-8px,
cards and panels 10-12px (phone and desktop grouped lists 12px), website
stages 20-24px, pills and avatars 999px / 50%.
