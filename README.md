# Stoic Quote SVG

A Go API that serves a daily quote as JSON for widgets and as an SVG for embeds.
Quotes come from the [Stoic Quote API](https://stoic.tekloon.net/stoic-quote) and the
[Dune Quotes API](https://duniverse.space/). Inspired by
[GitHub Readme Quotes](https://github.com/PiyushSuthar/github-readme-quotes).

## API

Base URL: `https://go-stoic-quotes-production.up.railway.app`

| Request | Result |
| --- | --- |
| `GET /stoic-quote?theme=daily` | JSON with the daily quote, author, UTC date, and palette. Omitting `theme` returns the same card. |
| `GET /stoic-quote-svg` | SVG with the `default` palette. |
| `GET /stoic-quote-svg?theme=daily` | SVG with the same quote and saved palette as the JSON endpoint. |
| `GET /stoic-quote-svg?theme=random` | SVG with a palette chosen on each server render. The choice can repeat. |
| `GET /stoic-quote-svg?theme=moonlight` | SVG with a specific named palette. Replace `moonlight` with any name below. |

### Named SVG themes

Theme names are case-sensitive. JSON always uses the daily palette.

- `default`, `defaultDarkModeSupport`, `chartreuse-dark`, `radical`, `merko`
- `gruvbox`, `tokyonight`, `catppuccin`, `catppuccin_latte`, `catppuccin_frappe`
- `catppuccin_macchiato`, `catppuccin_mocha`, `algolia`, `monokai`, `dracula`
- `nord`, `github`, `github_dark`, `github_blue`, `graywhite`
- `moonlight`, `hackerman`, `shadow_red`, `shadow_green`, `shadow_blue`

### Example JSON response

```json
{
  "quote": "The goal of life is living in agreement with Nature.",
  "author": "Zeno of Citium",
  "date": "2026-12-19",
  "theme": {
    "name": "algolia",
    "background": "#050F2C",
    "quote": "#00ADFE",
    "author": "#FEFEFE",
    "symbol": "#26BB85"
  }
}
```

Dates use `YYYY-MM-DD` in UTC. Colors use `#RRGGBB`; `theme.symbol` is the quotation-mark accent.

### Rollover, caching, and errors

- The first request after midnight UTC attempts to refresh the daily card. A successful refresh picks a palette different from the previous one.
- JSON and daily SVG responses use `Cache-Control: no-cache`, so cached copies must be revalidated before reuse. Default, named, and random SVG responses for the current day's quote can be cached for 24 hours, so a reload of `theme=random` may reuse an older render.
- If refresh fails, both endpoints serve the last saved quote. JSON keeps its original date, and daily SVG keeps its saved palette. Responses serving an older card use `Cache-Control: no-cache`. If there is no saved card, the endpoint returns `503 Service Unavailable`.

## Embedding the SVG

Use a named theme in Markdown, or replace it with `daily` to match the JSON card:

```markdown
![Stoic Quotes](https://go-stoic-quotes-production.up.railway.app/stoic-quote-svg?theme=moonlight)
```

## Self-hosting

Run `go run .`. The server listens on `PORT` (default `8080`) and saves the daily card to `QUOTE_FILE_PATH` (default `quoteOfTheDay.json`). Point `QUOTE_FILE_PATH` to a file in a writable persistent directory to retain the card across redeploys. Refreshes are coordinated within a single server instance.

## Demo

Visit <a href="https://go-stoic-quotes-production.up.railway.app/">Demo</a> to view.

## Example

<p align="center">
    <img src="https://go-stoic-quotes-production.up.railway.app/stoic-quote-svg?theme=random">
</p>

