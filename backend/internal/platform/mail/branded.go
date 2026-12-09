package mail

import (
	"bytes"
	"html/template"
	"strings"
)

// Branded is a NORAVE email in the house style: the diamond and serif wordmark, one rounded white sheet on warm
// paper, the ink pill button and a quiet footer. It renders the same in every mail app; Apple Mail
// also plays one gentle entrance, and nothing depends on it.
type Branded struct {
	Preheader string   // the preview line most mail apps show beside the subject; not shown in the email
	Title     string   // the heading
	Lines     []string // the paragraphs, plain text
	Button    string   // the button label
	URL       string   // where the button goes; also printed below for copying
	Note      string   // small print under the button, for example when the link stops working
	Footer    string   // the closing line under the card
}

// The look is the new store's (store frontend src/v2/palette.ts), like the shopper emails: warm paper, Maison's ink,
// a white sheet with round corners and the ink pill. The house serif (Cormorant Garamond, then Gelasio) for the
// wordmark and title, Inter for everything read; Gmail and Outlook, which load no web fonts, show Georgia.
var brandedTemplate = template.Must(template.New("branded").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="x-apple-disable-message-reformatting">
<meta name="color-scheme" content="light dark">
<meta name="supported-color-schemes" content="light dark">
<title>{{.Title}}</title>
<link href="https://fonts.googleapis.com/css2?family=Cormorant+Garamond:wght@500&family=Gelasio:wght@400&family=Inter:wght@400;500;600&display=swap" rel="stylesheet">
<style>
  body { margin: 0; padding: 0; -webkit-text-size-adjust: 100%; text-size-adjust: 100%; }
  table { border-collapse: collapse; }
  a { text-decoration-thickness: 1px; text-underline-offset: 3px; }
  .nrv-title { text-wrap: balance; }
  .nrv-copy { text-wrap: pretty; }
  @media (max-width: 600px) {
    .nrv-card { padding: 40px 24px 36px !important; }
    .nrv-title { font-size: 26px !important; }
    .nrv-shell { padding: 36px 16px 40px !important; }
  }
  @media (prefers-color-scheme: dark) {
    .nrv-page { background: #0c0c0c !important; }
    .nrv-card { background: #151514 !important; border-color: #2a2926 !important; }
    .nrv-ink { color: #f0ebe1 !important; }
    .nrv-copy { color: #e4dfd5 !important; line-height: 1.76 !important; }
    .nrv-muted { color: #a29c91 !important; }
    .nrv-line { background: #3a3732 !important; }
    .nrv-button { background: #f0ebe1 !important; }
    .nrv-button a { color: #151412 !important; }
    .nrv-link { color: #d8d2c7 !important; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .nrv-mark { animation: nrv-mark 1.6s cubic-bezier(0.16, 1, 0.3, 1) both; }
    .nrv-rise { animation: nrv-rise 1.2s cubic-bezier(0.16, 1, 0.3, 1) 0.45s both; }
  }
  @keyframes nrv-mark {
    from { opacity: 0; letter-spacing: 0.62em; }
    to   { opacity: 1; letter-spacing: 0.42em; }
  }
  @keyframes nrv-rise {
    from { opacity: 0; transform: translateY(10px); filter: blur(4px); }
    to   { opacity: 1; transform: none; filter: blur(0); }
  }
</style>
</head>
<body class="nrv-page" style="margin:0;padding:0;background:#f4f3f0;">
{{- if .Preheader}}
<div style="display:none;max-height:0;overflow:hidden;opacity:0;mso-hide:all;">{{.Preheader}}</div>
{{- end}}
<table role="presentation" width="100%" class="nrv-page" style="background:#f4f3f0;">
<tr><td align="center" class="nrv-shell" style="padding:56px 24px 56px;">
  <table role="presentation" width="100%" style="max-width:560px;border-collapse:separate;border-spacing:0;">
    <tr><td align="center" style="padding:0 0 36px;">
      <div class="nrv-ink" style="font-family:'Cormorant Garamond', Gelasio, Georgia, 'Times New Roman', serif;font-size:11px;line-height:1;color:#151412;">&#9670;</div>
      <div class="nrv-ink nrv-mark" style="font-family:'Cormorant Garamond', Gelasio, Georgia, 'Times New Roman', serif;font-size:26px;line-height:1;font-weight:500;letter-spacing:0.42em;padding-left:0.42em;text-transform:uppercase;color:#151412;margin-top:14px;">NORAVÉ</div>
      <div class="nrv-muted" style="font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:10px;line-height:1;font-weight:500;letter-spacing:0.32em;padding-left:0.32em;text-transform:uppercase;color:#6b665e;margin-top:12px;">Mission Control</div>
    </td></tr>
    <tr><td class="nrv-card" style="background:#ffffff;border:1px solid #e4e0d8;border-radius:22px;padding:52px 48px 44px;">
      <div class="nrv-rise">
        <h1 class="nrv-ink nrv-title" style="margin:0;font-family:'Cormorant Garamond', Gelasio, Georgia, 'Times New Roman', serif;font-size:34px;line-height:1.15;font-weight:500;letter-spacing:-0.005em;color:#151412;text-align:center;">{{.Title}}</h1>
        <table role="presentation" align="center" style="margin:26px auto 30px;">
          <tr>
            <td style="width:44px;vertical-align:middle;"><div class="nrv-line" style="height:1px;line-height:1px;font-size:1px;background:#e4e0d8;">&nbsp;</div></td>
            <td class="nrv-ink" style="padding:0 12px;font-family:'Cormorant Garamond', Gelasio, Georgia, 'Times New Roman', serif;font-size:9px;line-height:1;color:#151412;">&#9670;</td>
            <td style="width:44px;vertical-align:middle;"><div class="nrv-line" style="height:1px;line-height:1px;font-size:1px;background:#e4e0d8;">&nbsp;</div></td>
          </tr>
        </table>
        {{- range .Lines}}
        <p class="nrv-copy" style="margin:0 auto 18px;max-width:440px;font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:16px;line-height:1.75;font-weight:400;color:#4a463f;text-align:center;">{{.}}</p>
        {{- end}}
        {{- if .URL}}
        <table role="presentation" align="center" style="margin:34px auto 0;border-collapse:separate;">
          <tr><td class="nrv-button" style="background:#151412;border-radius:999px;">
            <a href="{{.URL}}" style="display:inline-block;padding:15px 34px;border-radius:999px;font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:14px;line-height:1;font-weight:600;color:#ffffff;text-decoration:none;">{{.Button}}</a>
          </td></tr>
        </table>
        {{- end}}
        {{- if .Note}}
        <p class="nrv-muted" style="margin:22px auto 0;max-width:400px;font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:13px;line-height:1.6;color:#6b665e;text-align:center;">{{.Note}}</p>
        {{- end}}
        {{- if .URL}}
        <div class="nrv-line" style="height:1px;line-height:1px;font-size:1px;background:#e4e0d8;margin:36px 0 22px;">&nbsp;</div>
        <p class="nrv-muted" style="margin:0;font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:12px;line-height:1.6;color:#6b665e;text-align:center;">Button not working? Copy this link into your browser.</p>
        <p style="margin:8px 0 0;font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:12px;line-height:1.6;text-align:center;word-break:break-all;"><a class="nrv-link" href="{{.URL}}" style="color:#3d3a35;">{{.URL}}</a></p>
        {{- end}}
      </div>
    </td></tr>
    <tr><td align="center" style="padding:32px 12px 0;">
      {{- if .Footer}}
      <p class="nrv-muted" style="margin:0 0 18px;max-width:420px;font-family:Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;font-size:12px;line-height:1.6;color:#6b665e;text-align:center;">{{.Footer}}</p>
      {{- end}}
      <p class="nrv-muted" style="margin:0;font-family:'Cormorant Garamond', Gelasio, Georgia, 'Times New Roman', serif;font-size:11px;line-height:1;letter-spacing:0.32em;padding-left:0.32em;text-transform:uppercase;font-variant-numeric:lining-nums;color:#6b665e;">NORAVÉ &nbsp;&#183;&nbsp; Estd 2026</p>
    </td></tr>
  </table>
</td></tr>
</table>
</body>
</html>
`))

// HTML renders the email. Every value is escaped; the link is only used when it is http or https.
func (b Branded) HTML() (string, error) {
	var out bytes.Buffer
	if err := brandedTemplate.Execute(&out, b); err != nil {
		return "", err
	}
	return out.String(), nil
}

// Text is the plain version for mail apps that show no HTML, in the same order as the HTML.
func (b Branded) Text() string {
	parts := []string{"◆\nNORAVÉ", b.Title}
	parts = append(parts, b.Lines...)
	if b.URL != "" {
		label := strings.TrimSpace(b.Button)
		if label == "" {
			label = "Open the link"
		}
		parts = append(parts, label+":\n"+b.URL)
	}
	if b.Note != "" {
		parts = append(parts, b.Note)
	}
	if b.Footer != "" {
		parts = append(parts, b.Footer)
	}
	return strings.Join(parts, "\n\n")
}
