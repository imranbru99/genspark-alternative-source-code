<p align="center"><img src="web/static/icon.svg" width="72" alt="Trestle logo"></p>
<h1 align="center">Trestle: Genspark alternative in Go</h1>
<p align="center">A self-hosted workbench that turns links, notes and Wikipedia articles into sourced reports, slide decks and data tables.<br>Full source code: public site, user panel, team roles, billing, support desk and admin.</p>

![A slide deck with figure check, sources and sharing](docs/screenshots/deck.jpg)

## What it does

Write down what the result should achieve, add your material and choose a form. Trestle reads the sources, shows each step and gives you something you can edit and show.

- **Reports** with a source number after each statement, tables and a section on what is not known
- **Slide decks** with four slide forms, speaker notes, a full-screen presenter with keyboard control, print to PDF and a download as one HTML file that works offline
- **Data tables** with editable cells, sorting, pasting from spreadsheets and CSV export
- **Sources**: up to 12 links per order, pasted notes or cells, and English Wikipedia; you can read the exact text Trestle used
- **Figure check**: lists numbers of two or more digits that appear in no source
- **One set of sources, three results**: turn a report into slides or a table without gathering again
- **Live progress** while sources are read and the text is written
- **Changes by request** when a language model is connected, such as "make slide 3 shorter"
- **Versions** you can open and restore; simultaneous edits are detected
- **Sharing**: private, for the workspace, or public under a link you can switch off
- **Briefs** for goals you use often and **looks** with your own colours and lettering, checked for readable contrast
- **REST API** to order pieces and collect the result

## Screenshots

| Order a piece | Watch it being made |
| --- | --- |
| ![Bench with goal, links and notes](docs/screenshots/bench.jpg) | ![Live steps](docs/screenshots/progress.jpg) |

| Report | Table with figure check |
| --- | --- |
| ![Report with sources](docs/screenshots/report.jpg) | ![Data table](docs/screenshots/table.jpg) |

| Edit slides with live preview | Present |
| --- | --- |
| ![Slide editor](docs/screenshots/editdeck.jpg) | ![Full-screen slide](docs/screenshots/present.jpg) |

| Edit a table | Looks |
| --- | --- |
| ![Table editor](docs/screenshots/edittable.jpg) | ![Look preview](docs/screenshots/look.jpg) |

| Public site | Mobile |
| --- | --- |
| ![Home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" width="260" alt="Slides on a phone"> |

The three pieces in the demo workspace are sample texts about an invented library, so that you can look around before you connect a model.

## API example

```bash
curl -X POST http://127.0.0.1:8080/api/v1/pieces \
  -H "Authorization: Bearer $API_KEY" \
  -d '{"kind": "deck", "goal": "Explain heat pumps to home owners", "wikipedia": true, "topics": ["Heat pump"]}'

curl http://127.0.0.1:8080/api/v1/pieces/12 -H "Authorization: Bearer $API_KEY"
```

The first call answers with the `id`. Ask for the piece until `status` is `ready` or `failed`. It then holds `markdown`, `slides` or `table`, together with `sources`.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Also team, API keys, model connection, activity log, sharing and deleting shared pieces |
| Editor | Order pieces, edit shared pieces, manage briefs and looks |
| Viewer | Read, present and export pieces shared with the workspace |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/genspark-alternative-source-code.git
cd genspark-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Trestle works without a language model: it picks the key sentences of your sources word for word and takes over tables it finds in pages and notes. For text written to fit your goal, and for changes by request, connect any endpoint that follows the OpenAI chat completions format, hosted or local. Models that follow instructions well and can write JSON give the best slides and tables. If the model fails, the piece says so and shows an extract instead.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- Sources are links, notes and English Wikipedia. There is no general web search, and pages that need JavaScript or a login cannot be read. PDF links are not supported.
- Without a language model, results are extracts: key sentences and tables taken from the sources, not new text.
- The figure check compares numbers only. It does not judge whether a statement is true or a number is used correctly.
- Decks are web slides. They print to PDF from the browser, but there is no PowerPoint export and slides hold text and tables, not pictures.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Trestle is an independent project. It is not affiliated with or endorsed by Genspark. The name is used only to describe the kind of product. No code, text or design was taken from it. Text from Wikipedia is available under CC BY-SA; keep the source list when you publish a piece that uses it.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
