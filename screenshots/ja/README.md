# Japanese UI screenshots

Current Japanese-first captures used by the root README preview:

| File | Route (mock) | Notes |
| --- | --- | --- |
| `dashboard.png` | `/offensive` | Assessment status (診断の状況) — tasks / findings / assets / tokens / activity |
| `findings.png` | `/function/findings` | Vulnerability list |
| `chat.png` | `/chat?c=1` | Human-in-the-loop dialogue with a populated mock session |

Regenerate with `NEXT_PUBLIC_MOCK=1 NEXT_PUBLIC_LOCALE=ja` Next on `:5173`, then:

```sh
node scripts/capture-ja-screenshots.mjs
```

Former Korean shots remain under [`../historical-ko/`](../historical-ko/).
