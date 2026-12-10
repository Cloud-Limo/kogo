# The front end's packages

Each package the pages use, and why (doc/way.md: a package joins the
front end by a decision the application records, with its reason).
`ci/check` fails when this list and `package.json` differ. Each is the
newest release at least seven days old on 10 Dec 2026.

| Package | Why |
| -- | -- |
| `react` | The pages are components with state: Conduit's own templates are markup to fill, and React is the most read way to fill it. |
| `react-dom` | React in a browser. |
| `vite` | Serves the pages in development, sends `/api` on to the Kogo server, and builds them; no configuration beyond a proxy. |
| `@vitejs/plugin-react` | Vite's reading of JSX. |
| `typescript` | Holds each call to the types `kogo ts` writes: the point of the calling layer. |
| `@types/react` | React's types. |
| `@types/react-dom` | React DOM's types. |
| `@playwright/test` | The one smoke test, and Conduit's own suite, which is written for it. |

Not taken: a router (the pages need the path and `history.pushState`,
twenty lines in `src/route.tsx`); a date library (the server formats
each date); a markdown renderer (an article's body is shown as
paragraphs of text, so Conduit's markdown is not rendered); a form
library (each form is read once, with `FormData`, and sent as it is);
a component kit (Conduit's CSS is the look).
