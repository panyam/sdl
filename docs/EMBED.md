# Embedding simulations in a page

A write-up can run a design next to the text that discusses it. Each `<sdl>` element on the page becomes a live block. It shows the system's diagram, its metric charts and its traffic controls. The simulation runs in the reader's browser, so a static page can host it (#133).

```html
<link rel="stylesheet" href="/sdl/embed/sdl-embed.css">
<script type="module" src="/sdl/embed/sdl-embed.js"></script>

<sdl src="v2.sdl" system="Shortener" placeholder="v2.svg"
     caption="v2: a cache in front of the store"></sdl>
```

## Attributes

| Attribute | Default | Meaning |
|---|---|---|
| `src` | none | The design's URL, relative to the page. Without it, the element's text is the design. |
| `system` | the design's first system | The system to run. |
| `show` | `diagram,metrics,controls` | The panels to show, in any order: `diagram`, `metrics`, `controls`, `source`. |
| `caption` | none | A line under the block. |
| `placeholder` | none | An image shown until the simulation draws its diagram. |
| `autostart` | `true` | `false` leaves the generators stopped until the reader presses Start. |

A design written inline must escape `<` and `&`, since the browser reads the element's text as HTML:

```html
<sdl system="Tiny">
import delay from "@stdlib/common.sdl"
component A { method Get() Bool { delay(10ms) return true } }
system Tiny(a A) { generator("g", a.Get, rate(10)) }
</sdl>
```

Imports of `@stdlib/` and `@patterns/` work, since the simulation embeds both. A design loaded from `src` can't import a sibling file by relative path yet.

## Placeholders

A block loads 11 MB of wasm before it can draw anything. Until then it shows the `placeholder` image, or an empty frame. The image can be any picture of the system. A hand-drawn summary works. Once #215 is fixed, `sdl diagram static <System> -f <file> --format svg` can make one.

## How blocks run

- Each block runs its own simulation worker, since a worker runs one system at a time. The page fetches and compiles the wasm once, and every block's worker reuses that compile.
- A block starts when it first scrolls into view. Its charts poll for new points only while it shows.
- A block of Uber MVP uses about 13 MB of wasm memory after 30 seconds of traffic.
- A worker runs Go on one thread. A load too heavy for it, such as Uber MVP at a million calls a second, stops it from answering anything, Stop included. While generators run, the block pings its worker once a second. A ping with no reply after 3 seconds sets `data-state="stalled"` and shows a banner. The banner's button ends the worker, starts a new one, and loads the design again with every generator stopped and the reader's rates kept (#226).

## Hosting the files

The bundle finds the simulation's files relative to its own address, so copy `dist/` with its layout intact:

```
dist/
  embed/sdl-embed.js, sdl-embed.css
  wasm/sdl.wasm
  wasm_exec.js
  wasmhost/worker.js
```

`make wasmbin dash` builds all of them. To serve the wasm files from somewhere else, mount the blocks yourself:

```js
import { mountAll } from '/sdl/embed/sdl-embed.js';
mountAll(document, { assetsBase: 'https://cdn.example.com/sdl/' });
```

The bundle mounts every `<sdl>` element on the page as soon as it loads. A `mountAll` call later mounts only the elements added since. `window.sdlBlocks` lists the page's blocks.

## Styling and theme

Blocks follow the page's theme through a `dark` class on any ancestor, usually `<html>`. The stylesheet leaves the host page's own styles alone: it adds no reset outside `.sdl-block`.

`dist/embed/demo.html` shows two Uber stages. With `sdl serve` running, open `/embed/demo.html`.
