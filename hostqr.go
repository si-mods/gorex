package main

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"gorex/internal/rex"
	"gorex/internal/rexapi"
	"gorex/locales"
)

// The settings window owns this dialog and its asynchronous endpoint lookup.
type hostPairQR struct {
	host, address                     string
	image                             ui.ImageSource
	open, loading, copied, copyFailed bool
	local                             bool
	// tailnet tells that the address is the gateway's tailnet one, which
	// the device must be on the same tailnet as; the local network's
	// needs the same network as the address.
	tailnet bool
	// rexGo is this machine's code for Rex Go, of its tailcat address: a
	// secret, so it is never logged. The dialog shows the link as
	// copyable text (docs/WEB-006-tailcat.md): the web client's Add host
	// takes the same rexgo://tailcat string the code encodes.
	rexGo bool
	// directAddress and directImage hold the optional same-network-only
	// code (Reachable at direct tailcat address, or the LAN listener's
	// URL when Reachable at is off), offered behind an explicit "Same
	// network only" choice (tab == 1) in the Rex Go QR dialog.
	directAddress string
	directImage   ui.ImageSource
	directIsLAN   bool
	// pairedDevice is the name of the device just approved from this
	// dialog, so it can show a brief "Paired" confirmation step.
	pairedDevice string
	// showQR lets the user return to the QR code even while a request
	// is pending (e.g. to scan a second device).
	showQR bool
	// tab is the code the dialog shows when a second choice is offered:
	// for Rex Go QR, 0 is the relay address (off-LAN) and 1 is same-network
	// only; for a local listener with a web link, 0 is the address's own
	// code and 1 is the page's (rexapi.WebOrigin).
	tab int
	// webImage is the code for the page at rexapi.WebOrigin, opened with
	// this listener's address, certificate hash and pairing token
	// (rexapi.LANConfig.WebPairURL); nil when the listener has no leg to
	// put in it. It holds a credential, so the page keeps the image and
	// says where it leads, never the link itself. webTrusted is whether
	// this computer lets that page in (rexapi.LoadWeb).
	webURL                     string
	webImage                   ui.ImageSource
	webTrusted, webAllowFailed bool
	webOpenFailed              bool
	webErr                     string
}

// localRexPairs are this computer's Rex pairing addresses: the gateway's
// tailnet HTTPS address, as "gorex rexapi pair" shows it, and the local
// network listener's, for a phone on the same network. The code holds the
// address only. Neither waits, so the server page draws them every
// frame: the tailnet's is the gateway's last answer
// (rexapi.CachedPairURL), and a new one draws the window again; the
// listener's comes from the settings the page's poll reads.
func localRexPairs() (tailnet, lan string) {
	win := settingsUI.win
	tailnet = rexapi.CachedPairURL(func() {
		if win != nil {
			win.Update(func() {})
		}
	})
	return tailnet, remoteUI.lan.PairURL(remoteUI.lanStatus)
}

func (a *App) openLocalPairQR() {
	address, lan := localRexPairs()
	tailnet := address != ""
	if !tailnet {
		address = lan
	}
	_, image := mobilePairQR(address)
	if image != nil {
		name, _, _ := a.hostIdentity()
		page := &hostPairQR{host: name, address: address, image: image, open: true, local: true, tailnet: tailnet}
		// The page's code, and whether this computer lets the page in. A
		// listener that is off, holds no token or has no WebTransport leg
		// gives no link: the page could not reach it anyway.
		if web := remoteUI.lan.WebPairURL(remoteUI.lanStatus, rexapi.WebOrigin); web != "" {
			page.webURL = web
			page.webImage = qrImage(web)
			page.webTrusted = trustsWebOrigin(rexapi.TailnetDir(), rexapi.WebOrigin)
		}
		remoteUI.pairQR = page
	}
}

// openWebLink opens a page in the browser. A test replaces it, as the test
// backend opens none.
var openWebLink = mygo.Shell.OpenExternal

// trustsWebOrigin tells whether this computer lets the page at origin in
// (rexapi.LoadWeb), which the pair dialog's web tab adds when it does not.
func trustsWebOrigin(dir, origin string) bool {
	c, err := rexapi.LoadWeb(dir)
	if err != nil {
		return false
	}
	for _, o := range c.Origins {
		if o == origin {
			return true
		}
	}
	return false
}

func openHostPairQR(h *hostConn) {
	win := settingsUI.win
	if win == nil {
		return
	}
	page := &hostPairQR{host: h.label(), open: true, loading: true}
	remoteUI.pairQR = page
	target := h.Address
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var address string
		var image ui.ImageSource
		if c, err := rex.ConnectRemote(ctx, target); err == nil {
			hello, err := c.Hello()
			c.Close()
			if err == nil {
				address, image = mobilePairQR(hello.RexPairURL)
			}
		}
		win.Update(func() {
			if remoteUI.pairQR == page {
				page.address, page.image, page.loading = address, image, false
			}
		})
	}()
}

// openRexGoQR opens the pairing window and shows this machine's code for
// Rex Go (docs/IOS-002-tailcat.md, Pairing a phone). It offers the public
// relay address by default (works off-LAN), with any direct/LAN address
// behind an explicit "Same network only" choice. The address goes into
// the image and the copyable link only: never a log.
func (a *App) openRexGoQR() {
	name, _, _ := a.hostIdentity()
	_, lan := localRexPairs()
	// Set off the UI thread, read on it once the change is done.
	var image, directImage ui.ImageSource
	var link, directLink string
	var directIsLAN bool
	a.remoteDo(func(srv *rex.Client) error {
		if err := srv.StartPairing(); err != nil {
			return err
		}
		st, err := srv.RemoteStatus()
		if err == nil && st.Address != "" {
			link = rexGoPairURL(st.Address, name)
			image = qrImage(link)
		}
		if err == nil && st.ReachableAddress != "" {
			directLink = rexGoPairURL(st.ReachableAddress, name)
			directImage = qrImage(directLink)
		} else if err == nil && lan != "" {
			directLink, directImage = mobilePairQR(lan)
			directIsLAN = directImage != nil
		}
		return err
	}, func() {
		remoteUI.pairQR = &hostPairQR{
			host:          name,
			address:       link,
			image:         image,
			directAddress: directLink,
			directImage:   directImage,
			directIsLAN:   directIsLAN,
			open:          true,
			rexGo:         true,
		}
	})
}

// rexGoPairURL is the code Rex Go pairs by: the tailcat address and the
// machine's name, rexgo://tailcat?a=<address>&n=<name>. A space is %20,
// as Rex Go reads no + for one.
func rexGoPairURL(address, name string) string {
	q := url.Values{"a": {address}, "n": {name}}.Encode()
	return "rexgo://tailcat?" + strings.ReplaceAll(q, "+", "%20")
}

// mobilePairQR returns the code for a Rex pairing address, and the
// address to show and copy: a bare http(s) origin, or the local network
// listener's with its pairing token, http://IP:PORT/#k=TOKEN
// (rexapi.LANConfig.PairURL). Anything else is no code.
func mobilePairQR(address string) (string, ui.ImageSource) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery {
		return "", nil
	}
	if u.Fragment == "" {
		if u.Path != "" {
			return "", nil
		}
	} else if u.Path != "/" || !strings.HasPrefix(u.Fragment, "k=") || len(u.Fragment) == len("k=") {
		return "", nil
	}
	img := qrImage(address)
	if img == nil {
		return "", nil
	}
	return address, img
}

// qrImage is s as a QR code; nil when it doesn't fit one.
func qrImage(s string) ui.ImageSource {
	code, err := qr.Encode(s, qr.M)
	if err != nil {
		return nil
	}
	img, err := ui.DecodeImage(code.PNG())
	if err != nil {
		return nil
	}
	return img
}

// pairQRCode draws a pairing code: a scanner expects the white behind it,
// inside the panel's corner radius.
func pairQRCode(img ui.ImageSource, label string) {
	k := colorsOf()
	ui.Row().Style(ui.Style{Justify: style.Center, Margin: style.Pad(2, 0, 2, 0)}).Children(func() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Column().Style(ui.Style{Padding: style.Pad(10), Radius: k.radius(radiusL), Background: style.RGB(255, 255, 255)}).Children(func() {
			ui.Image(img).Style(ui.Style{Width: 208, Height: 208}).Label(label)
		})
	})
}

func (a *App) hostPairQRSheet(k *colors, page *hostPairQR) {
	c := ui.Current()
	title := locales.HostsRexQRTitle(page.host)
	if page.rexGo {
		title = locales.RemoteRexGoQRTitle(page.host)
	}
	// The web tab's code opens a browser, not Rex: it says so.
	if page.webImage != nil && page.tab == 1 {
		title = locales.HostsPairWebTitle(page.host)
	}
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep page.open in a *ui.Signal and pass it
	ui.DialogBase(&page.open, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		// The backdrop dims the window; the glass is the panel's, as in
		// the other sheets over the app.
		backdrop.Background(k.backdrop)
		dialogPanel(panel, k, 360).Style(ui.Style{Gap: 14}).Role(ui.RoleDialog).Label(title)
		// Rex Go pairing uses a calm 3-step flow:
		// 1. Scan QR -> 2. Confirm fingerprint & Approve -> 3. Paired.
		if page.rexGo && len(remoteUI.st.Pending) > 0 && !page.showQR {
			a.rexGoApproveStep(k, page)
			return
		}
		if page.rexGo && page.pairedDevice != "" && len(remoteUI.st.Pending) == 0 && !page.showQR {
			rexGoPairedStep(k, page)
			return
		}
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(title).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text})
		// A listener with a web link offers both codes: this address's,
		// for Rex, and the page's, for a browser on the same network.
		// A Rex Go QR dialog offers the off-LAN relay address by default,
		// with any direct/LAN address behind "Same network only".
		web := page.webImage != nil
		hasSameNet := page.rexGo && page.directImage != nil
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if web {
			// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep page.tab in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			ui.Segmented(&page.tab, locales.HostsPairCodeAddress(), locales.HostsPairCodePage()).Label(title).Changed()
		} else if hasSameNet {
			// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep page.tab in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			if ui.Segmented(&page.tab, locales.RemoteQRRelay(), locales.RemoteQRSameNetwork()).Label(title).Changed() {
				page.copied, page.copyFailed = false, false
			}
		}
		activeImage, activeAddr := page.image, page.address
		sameNetSelected := hasSameNet && page.tab == 1
		if sameNetSelected {
			activeImage, activeAddr = page.directImage, page.directAddress
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case page.loading:
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsRexQRLoading()).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted, LineHeight: 1.35})
		case web && page.tab == 1:
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsPairWebHint(rexapi.WebOrigin)).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, LineHeight: 1.35})
			// The browser this dialog runs beside is the usual one, so
			// it opens there; the code is for a phone on the network.
			if page.webTrusted {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsPairWebTrusted()).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted, LineHeight: 1.3})
			} else {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsPairWebUntrusted()).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted, LineHeight: 1.3})
				// TODO(mygo 1.0): this handler changes page.webAllowFailed, page.webTrusted, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.HostsPairWebTrust(rexapi.WebOrigin)).Key("trust-web").OnClick(func() {
					if _, err := rexapi.AllowWebOrigin(rexapi.TailnetDir(), rexapi.WebOrigin); err != nil {
						page.webAllowFailed, page.webErr = true, err.Error()
					} else {
						page.webTrusted, page.webAllowFailed = true, false
					}
				})
			}
			if page.webAllowFailed {
				// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsPairWebTrustFailed(page.webErr)).Style(ui.Style{FontSize: fontSubhead, TextColor: k.danger, LineHeight: 1.3})
			}
			// TODO(mygo 1.0): this handler changes page.webOpenFailed, page.webErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.HostsPairWebOpen()).Key("open-web").OnClick(func() {
				if err := openWebLink(page.webURL); err != nil {
					page.webOpenFailed, page.webErr = true, err.Error()
				} else {
					page.webOpenFailed = false
				}
			})
			if page.webOpenFailed {
				// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsPairWebOpenFailed(page.webErr)).Style(ui.Style{FontSize: fontSubhead, TextColor: k.danger, LineHeight: 1.3})
			}
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsPairWebScan()).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted, LineHeight: 1.3})
			pairQRCode(page.webImage, title)
		case activeImage != nil:
			transport := locales.RemoteQRTransportTailnet()
			hint := locales.HostsRexQRHint()
			switch {
			case sameNetSelected && page.directIsLAN:
				transport = locales.RemoteQRTransportLAN()
				hint = locales.HostsLocalLanRexQRHint()
			case sameNetSelected:
				transport = locales.RemoteQRTransportDirect()
			case page.rexGo:
				transport = locales.RemoteQRTransportRelay()
			case page.local && !page.tailnet:
				transport = locales.RemoteQRTransportLAN()
				hint = locales.HostsLocalLanRexQRHint()
			case page.local:
				transport = locales.RemoteQRTransportTailnet()
				hint = locales.HostsLocalRexQRHint()
			}
			if page.rexGo {
				// Step 1 (Scan): minimal, calm — transport line, QR code, and
				// live window countdown. The raw rexgo:// link stays behind
				// Copy link so it does not clutter the sheet.
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(transport).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted, LineHeight: 1.3})
				pairQRCode(activeImage, title)
				if remoteUI.st.Pairing.Open && (!sameNetSelected || !page.directIsLAN) {
					ui.Row().Style(ui.Style{Justify: style.Center}).Children(func() {
						statusLine(k, k.attention, locales.RemotePairWaiting(pairingLeft(remoteUI.st.Pairing.ExpiresAt, c.Now())))
					})
					// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
					c.After(time.Second)
				}
			} else {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(transport).Style(ui.Style{FontSize: fontSubhead, FontWeight: 600, TextColor: k.text, LineHeight: 1.3})
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(hint).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, LineHeight: 1.35})
				pairQRCode(activeImage, title)
				if activeAddr != "" {
					// The pairing token stays in the code and the copy, off
					// the screen.
					shown, _, _ := strings.Cut(activeAddr, "#")
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(shown).Style(ui.Style{Font: monoFamily(), FontSize: fontSubhead, TextColor: k.text, MaxLines: 1}).Label(shown)
				}
			}
		case page.rexGo:
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.RemoteRexGoQRUnavailable()).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, LineHeight: 1.35})
		default:
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsRexQRUnavailable()).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, LineHeight: 1.35})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if page.copyFailed {
			// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsRexQRCopyFailed()).Style(ui.Style{FontSize: fontSubhead, TextColor: k.danger, LineHeight: 1.3})
		}
		ui.Row().Style(ui.Style{Gap: 8, Align: style.Center, Margin: style.Pad(4, 0, 0, 0)}).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if page.rexGo && page.showQR && len(remoteUI.st.Pending) > 0 {
				// TODO(mygo 1.0): this handler changes page.showQR, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.PrimaryButton(locales.RemoteApprove()).Key("back-approve").OnClick(func() {
					page.showQR = false
				})
			}
			ui.Spacer()
			// The web tab's code holds the token too: a copy of the other
			// address's link would be a different code than the one shown.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if activeImage != nil && activeAddr != "" && !(web && page.tab == 1) {
				label := locales.HostsRexQRCopy()
				if page.copied {
					label = locales.HostsRexQRCopied()
				}
				// TODO(mygo 1.0): this handler changes page.copied, page.copyFailed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(label).Key("copy").OnClick(func() {
					err := mygo.Clipboard.Write(transfer.TextData(activeAddr))
					page.copied, page.copyFailed = err == nil, err != nil
				})
			}
			// TODO(mygo 1.0): this handler changes page.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.HostsRexQRClose()).Key("close").OnClick(func() {
				page.open = false
			})
		})
	})
	if !page.open {
		remoteUI.pairQR = nil
	}
}

// rexGoApproveStep is step 2 of the Rex Go QR sheet: once a device scans
// the code, the QR steps aside for a focused fingerprint verification and
// Approve / Reject view.
func (a *App) rexGoApproveStep(k *colors, page *hostPairQR) {
	c := ui.Current()
	p := remoteUI.st.Pending[0]
	fp := rex.Fingerprint(p.PublicKey)
	ui.Column().Style(ui.Style{Align: style.Center, Gap: 8, Margin: style.Pad(4, 0, 0, 0)}).Children(func() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Width: 40, Height: 40, Radius: k.radius(radiusM), Background: k.accent, Align: style.Center, Justify: style.Center}).Children(func() {
			glyphIcon("laptop", 20, k.accentText)
		})
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.RemoteQRApproveTitle(p.Name)).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text})
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.RemoteQRApproveHint()).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, LineHeight: 1.35})
	})
	// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.panelBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	ui.Row().Style(ui.Style{Justify: style.Center, Padding: style.Pad(14, 20), Radius: k.radius(radiusM), Background: k.panel, BorderWidth: 1, BorderColor: k.panelBorder}).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(fp).Style(ui.Style{Font: monoFamily(), FontSize: fontCodeSmall, FontWeight: 700, TextColor: k.text}).Label(fp)
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if remoteUI.st.Pairing.Open {
		ui.Row().Style(ui.Style{Justify: style.Center}).Children(func() {
			statusLine(k, k.attention, locales.RemotePairWaiting(pairingLeft(remoteUI.st.Pairing.ExpiresAt, c.Now())))
		})
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second)
	}
	ui.Row().Style(ui.Style{Gap: 8, Align: style.Center, Margin: style.Pad(4, 0, 0, 0)}).Children(func() {
		// TODO(mygo 1.0): this handler changes page.showQR, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(locales.RemoteQRShowCode()).Key("qr-show").OnClick(func() {
			page.showQR = true
		})
		ui.Spacer()
		ui.Button(locales.RemoteReject()).Key("qr-reject").Disabled(remoteUI.busy).OnClick(func() {
			a.remoteDo(func(srv *rex.Client) error { return srv.RejectPairing(p.PublicKey) }, nil)
		})
		ui.PrimaryButton(locales.RemoteApprove()).Key("qr-approve").Disabled(remoteUI.busy).OnClick(func() {
			name, pub := p.Name, p.PublicKey
			a.remoteDo(func(srv *rex.Client) error { return srv.ApprovePairing(pub) }, func() {
				page.pairedDevice = name
			})
		})
	})
}

// rexGoPairedStep is step 3 of the Rex Go QR sheet: a brief confirmation
// once the device is approved, with Done or Pair another.
func rexGoPairedStep(k *colors, page *hostPairQR) {
	ui.Column().Style(ui.Style{Align: style.Center, Gap: 8, Margin: style.Pad(8, 0, 8, 0)}).Children(func() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.busy) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Width: 40, Height: 40, Radius: k.radius(radiusM), Background: k.busy, Align: style.Center, Justify: style.Center}).Children(func() {
			glyphIcon("check", 20, k.accentText)
		})
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.RemoteQRPairedTitle(page.pairedDevice)).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text})
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.RemoteQRPairedHint(page.host)).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, LineHeight: 1.35})
	})
	ui.Row().Style(ui.Style{Gap: 8, Align: style.Center, Margin: style.Pad(4, 0, 0, 0)}).Children(func() {
		// TODO(mygo 1.0): this handler changes page.pairedDevice, page.showQR, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(locales.RemoteQRPairAnother()).Key("qr-another").OnClick(func() {
			page.pairedDevice = ""
			page.showQR = false
		})
		ui.Spacer()
		// TODO(mygo 1.0): this handler changes page.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.PrimaryButton(locales.RemoteQRDone()).Key("qr-done").OnClick(func() {
			page.open = false
		})
	})
}
