# Design of the website

The page is a film about the program, in the program's own look: dark liquid colour, 3D glass objects, thin large type.
Everything comes from the window itself (`ui/src`), so page and program change together.

## Colour

| Name | Value | Role |
| --- | --- | --- |
| `--ink` | `#ffffff` | headings, main text |
| `--ink-2` | `rgba(255,255,255,.76)` | body text; never on a surface lighter than the sky |
| `--ink-3` | `rgba(255,255,255,.58)` | small notes from 14 px, only on the dark skies |
| `--night` | `#17131f` | text on the white button |
| `--hot` | hue of the chapter (`HUE[id].hot` in `ui/src/modules.js`) | numbers, ticks, toggles, one accent per chapter |
| sky | palettes in `ui/src/bg.js` | background of a chapter, painted by one shader for the whole page |
| `--bad` | `#ff6b6b` | the failing drive, nothing else |

One sky per chapter. The sky melts from one palette to the next, there are no hard section borders.

## Type

Inter (Latin) and Vazirmatn (Persian), both variable, both served by us.

| Token | Size | Weight en / fa | Use |
| --- | --- | --- | --- |
| `--t-hero` | 48 to 112 px | 300 / 350 | headline of the page |
| `--t-1` | 38 to 80 px | 300 / 350 | headline of a chapter |
| `--t-num` | 72 to 190 px | 200 / 250 | the one big number of a chapter |
| `--t-2` | 24 to 34 px | 400 / 450 | subtitles of the film |
| `--t-body` | 18 to 20 px | 400 | text, at most 60 characters a line |
| `--t-small` | 15 px | 500 | facts, labels |

Latin headlines are set tight (`-.035em`); Persian ones never get letter spacing and more line height (1.3).

## Space and shape

Steps of 8 px. Page margin `clamp(20px, 5.5vw, 96px)`, widest content 1320 px.
Radius: 14 px buttons, 20 px rows, 28 px panels, full for the bar and the round button.
Glass: 9 % white, a 1 px light edge that is brightest at the top left, blur behind. Used for things that float, not for sections.

## Components

- **Button**: white, dark text, 56 px high. The only filled button; it always means download and leads to the field. Hover lifts the brightness, focus shows a 3 px ring.
- **Field**: dark glass, 60 px high, light edge, label above it. One on the page: the email address before the download. What is wrong stands right under it.
- **Quiet button**: glass, white text.
- **Round button**: the one of the program, only in the download chapter.
- **Row**: icon, name, explanation, state. Same rows as in the program.
- **Subtitle**: one line and a smaller second line under the window, like in a cinema.
- **Notice**: dark glass, who speaks in `--hot`, what it says in white, a switch. Only in the chapter about Windows.
- **Slip**: a file name on cream paper; **folder**: amber, with a white number for what is in it.

## Pictures

- 3D objects are rendered in Blender (`art/`), films with transparency; every film has a still.
- The window is filmed from the real program with sample data (`tools/record.mjs`), never drawn.
- No stock photos, no emoji, no logos of other companies.

## Motion

- Scrolling is never taken over. It moves the picture inside a chapter; the page itself scrolls as always.
- One idea per chapter: fly into the screen, junk into the fan, the noise of Windows switched off, copies into one, loose
  files into folders, dive into the drive.
- After a chapter that moves may come one that is only read: names on one side, one sentence each on the other, thin lines.
- Things that float in never cover each other's words; on a small screen fewer of them come.
- With "reduce motion" or without JavaScript the same content stands still, one block below the other.
