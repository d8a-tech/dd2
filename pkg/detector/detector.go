package detector

import (
	"errors"
	"regexp"
	"strings"

	"github.com/d8a-tech/dd2/v2/pkg/clienthints"
	"github.com/d8a-tech/dd2/v2/pkg/common"
	"github.com/d8a-tech/dd2/v2/pkg/internal/bots"
	"github.com/d8a-tech/dd2/v2/pkg/internal/browser"
	"github.com/d8a-tech/dd2/v2/pkg/internal/camera"
	"github.com/d8a-tech/dd2/v2/pkg/internal/carbrowser"
	"github.com/d8a-tech/dd2/v2/pkg/internal/console"
	"github.com/d8a-tech/dd2/v2/pkg/internal/feedreader"
	"github.com/d8a-tech/dd2/v2/pkg/internal/hbbtv"
	"github.com/d8a-tech/dd2/v2/pkg/internal/library"
	"github.com/d8a-tech/dd2/v2/pkg/internal/mediaplayer"
	"github.com/d8a-tech/dd2/v2/pkg/internal/mobile"
	"github.com/d8a-tech/dd2/v2/pkg/internal/mobileapp"
	"github.com/d8a-tech/dd2/v2/pkg/internal/notebook"
	"github.com/d8a-tech/dd2/v2/pkg/internal/operatingsystem"
	"github.com/d8a-tech/dd2/v2/pkg/internal/pim"
	"github.com/d8a-tech/dd2/v2/pkg/internal/shelltv"
	"github.com/d8a-tech/dd2/v2/pkg/internal/vendorfragment"
)

// DeviceDetector is the main orchestrator for user agent parsing.
type DeviceDetector struct {
	botFactory         *bots.ParserFactory
	osFactory          *operatingsystem.ParserFactory
	feedReaderFactory  *feedreader.ParserFactory
	mobileAppFactory   *mobileapp.ParserFactory
	mediaPlayerFactory *mediaplayer.ParserFactory
	pimFactory         *pim.ParserFactory
	browserFactory     *browser.ParserFactory
	browserHints       *browser.BrowserHints
	libraryFactory     *library.ParserFactory
	mobileAppHints     *mobileapp.AppHints
	vendor             *vendorfragment.ParserFactory
	hbbtvFactory       *hbbtv.ParserFactory
	shelltvFactory     *shelltv.ParserFactory
	notebookFactory    *notebook.ParserFactory
	consoleFactory     *console.ParserFactory
	carFactory         *carbrowser.ParserFactory
	cameraFactory      *camera.ParserFactory
	mobileFactory      *mobile.ParserFactory

	// Device parser factories for televisions, shell TVs and portable players.
	televisions, shells, players *mobile.ParserFactory

	// Configuration
	skipBotDetection      bool
	discardBotInformation bool
	clientParserGating    ClientParserGatingMode

	// Factory options to propagate to all parser factories
	factoryOpts []common.FactoryOption
	shared      *common.SharedMatcher
	compileInto *common.Database // set only by CompileDatabase
	matcherData []byte           // precompiled database, see WithMatcherDatabase
	matcherPath string           // database cache file, see WithMatcherFile
}

// Option configures the DeviceDetector.
type Option func(*DeviceDetector)

// Client parser names used for per-parse stats.
const (
	ClientParserFeedReader  = "feed_reader"
	ClientParserMobileApp   = "mobile_app"
	ClientParserMediaPlayer = "media_player"
	ClientParserPIM         = "pim"
	ClientParserBrowser     = "browser"
	ClientParserLibrary     = "library"
)

// ClientParserCounter tracks parser attempts and successes.
type ClientParserCounter struct {
	Attempts  int `json:"attempts"`
	Successes int `json:"successes"`
}

// ClientParserStats stores counters for each client parser family.
type ClientParserStats struct {
	FeedReader  ClientParserCounter `json:"feed_reader"`
	MobileApp   ClientParserCounter `json:"mobile_app"`
	MediaPlayer ClientParserCounter `json:"media_player"`
	PIM         ClientParserCounter `json:"pim"`
	Browser     ClientParserCounter `json:"browser"`
	Library     ClientParserCounter `json:"library"`
}

// Add merges another stats snapshot into s.
func (s *ClientParserStats) Add(other ClientParserStats) {
	s.FeedReader.Attempts += other.FeedReader.Attempts
	s.FeedReader.Successes += other.FeedReader.Successes
	s.MobileApp.Attempts += other.MobileApp.Attempts
	s.MobileApp.Successes += other.MobileApp.Successes
	s.MediaPlayer.Attempts += other.MediaPlayer.Attempts
	s.MediaPlayer.Successes += other.MediaPlayer.Successes
	s.PIM.Attempts += other.PIM.Attempts
	s.PIM.Successes += other.PIM.Successes
	s.Browser.Attempts += other.Browser.Attempts
	s.Browser.Successes += other.Browser.Successes
	s.Library.Attempts += other.Library.Attempts
	s.Library.Successes += other.Library.Successes
}

func (s *ClientParserStats) counter(name string) *ClientParserCounter {
	switch name {
	case ClientParserFeedReader:
		return &s.FeedReader
	case ClientParserMobileApp:
		return &s.MobileApp
	case ClientParserMediaPlayer:
		return &s.MediaPlayer
	case ClientParserPIM:
		return &s.PIM
	case ClientParserBrowser:
		return &s.Browser
	case ClientParserLibrary:
		return &s.Library
	default:
		return nil
	}
}

// ClientParserGatingMode controls parseClient shortcuts and heuristic gates.
type ClientParserGatingMode int

const (
	// ClientParserGatingFull enables exact app-id shortcuts and heuristic parser gates.
	ClientParserGatingFull ClientParserGatingMode = iota
	// ClientParserGatingExactOnly enables only exact app-id shortcuts.
	ClientParserGatingExactOnly
	// ClientParserGatingDisabled disables parseClient shortcuts and heuristic gates.
	ClientParserGatingDisabled
)

// WithSkipBotDetection skips bot detection.
func WithSkipBotDetection() Option {
	return func(d *DeviceDetector) {
		d.skipBotDetection = true
	}
}

// WithDiscardBotInformation discards detailed bot information.
func WithDiscardBotInformation() Option {
	return func(d *DeviceDetector) {
		d.discardBotInformation = true
	}
}

// WithClientParserGating sets parseClient gating behavior.
func WithClientParserGating(mode ClientParserGatingMode) Option {
	return func(d *DeviceDetector) {
		d.clientParserGating = mode
	}
}

// New builds a detector. Rules are matched with the compiled matcher; see
// WithMatcherDatabase and WithMatcherFile for where its database comes from.
func New(opts ...Option) (*DeviceDetector, error) {
	d, err := newDetector(opts)
	if !errors.Is(err, common.ErrStaleDatabase) {
		return d, err
	}
	// A cache file written by another dd2 version is rebuilt, never trusted.
	probe := &DeviceDetector{}
	for _, opt := range opts {
		opt(probe)
	}
	if probe.matcherPath == "" || probe.matcherData != nil {
		return nil, err
	}
	data, cerr := writeMatcherFile(probe.matcherPath)
	if cerr != nil {
		return nil, errors.Join(err, cerr)
	}
	return newDetector(append(opts[:len(opts):len(opts)], WithMatcherDatabase(data)))
}

func newDetector(opts []Option) (*DeviceDetector, error) {
	d := &DeviceDetector{clientParserGating: ClientParserGatingExactOnly}
	for _, opt := range opts {
		opt(d)
	}
	d.shared = &common.SharedMatcher{Database: d.compileInto}
	if d.compileInto == nil {
		db, err := d.loadMatcherDatabase()
		if err != nil {
			return nil, err
		}
		d.shared.Database = db
	}
	d.factoryOpts = []common.FactoryOption{
		func(c *common.FactoryConfig) { c.Shared = d.shared },
	}
	var err error
	d.vendor, err = vendorfragment.NewParserFactory(d.factoryOpts...)
	if err != nil {
		return nil, err
	}
	d.televisions, err = mobile.NewDeviceFactory("televisions", d.factoryOpts...)
	if err != nil {
		return nil, err
	}
	d.shells, err = mobile.NewDeviceFactory("shell_tv", d.factoryOpts...)
	if err != nil {
		return nil, err
	}
	d.players, err = mobile.NewDeviceFactory("portable_media_player", d.factoryOpts...)
	if err != nil {
		return nil, err
	}
	var errs []error
	add := func(err error) { errs = append(errs, err) }
	d.botFactory, err = bots.NewParserFactory(d.factoryOpts...)
	add(err)
	d.browserFactory, err = browser.NewParserFactory(d.factoryOpts...)
	add(err)
	d.feedReaderFactory, err = feedreader.NewParserFactory(d.factoryOpts...)
	add(err)
	d.cameraFactory, err = camera.NewParserFactory(d.factoryOpts...)
	add(err)
	d.osFactory, err = operatingsystem.NewParserFactory(d.factoryOpts...)
	add(err)
	d.mobileFactory, err = mobile.NewParserFactory(d.factoryOpts...)
	add(err)
	d.mobileAppFactory, err = mobileapp.NewParserFactory(d.factoryOpts...)
	add(err)
	d.mediaPlayerFactory, err = mediaplayer.NewParserFactory(d.factoryOpts...)
	add(err)
	d.pimFactory, err = pim.NewParserFactory(d.factoryOpts...)
	add(err)
	d.libraryFactory, err = library.NewParserFactory(d.factoryOpts...)
	add(err)
	d.hbbtvFactory, err = hbbtv.NewParserFactory(d.factoryOpts...)
	add(err)
	d.shelltvFactory, err = shelltv.NewParserFactory(d.factoryOpts...)
	add(err)
	d.notebookFactory, err = notebook.NewParserFactory(d.factoryOpts...)
	add(err)
	d.consoleFactory, err = console.NewParserFactory(d.factoryOpts...)
	add(err)
	d.carFactory, err = carbrowser.NewParserFactory(d.factoryOpts...)
	add(err)
	d.browserHints, err = browser.NewBrowserHints()
	add(err)
	d.mobileAppHints, err = mobileapp.NewAppHints()
	add(err)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if err := d.shared.Build(); err != nil {
		return nil, err
	}
	return d, nil
}

// ParseResult contains the parsed detection result with helper methods.
type ParseResult struct {
	userAgent   string
	clientHints *clienthints.ClientHints

	bot    *bots.BotMatch
	client *ClientMatch
	os     *operatingsystem.Match
	device DeviceType
	stats  ClientParserStats

	// Brand and model from device detection
	brand string
	model string
}

// Parse parses a user agent string and returns the result.
func (d *DeviceDetector) Parse(ua string, ch *clienthints.ClientHints) *ParseResult {
	scan := d.shared.NewScan()
	defer scan.Release()
	ch = facebookAppHints(ua, ch, scan)
	result := &ParseResult{
		userAgent:   ua,
		clientHints: ch,
		device:      DeviceTypeUnknown,
	}

	// Bot detection first
	if !d.skipBotDetection {
		result.bot = d.botFactory.NewParser(ua).ParseWithScan(scan)
		if d.discardBotInformation && result.bot != nil {
			result.bot = &bots.BotMatch{Name: ""}
		}

		// If bot detected, skip other parsing (PHP behavior)
		if result.bot != nil {
			return result
		}
	}

	// Parse client in PHP order: FeedReader, MobileApp, MediaPlayer, PIM, Browser, Library
	d.parseClient(result, ua, ch, scan)

	// Parse OS
	result.os = d.osFactory.NewParser(ua, operatingsystem.WithClientHints(ch)).ParseWithScan(scan)

	// Detect device type from device parsers
	d.detectDevice(result, ua, scan)

	// Apply heuristics to determine device type if not yet detected
	d.applyHeuristics(result, ua, scan)

	return result
}

var facebookApp = regexp.MustCompile(`(?i)FBAB/([a-z0-9.]+)`)

// facebookAppHints replaces client hints without an app by the app named in the
// user agent of a Facebook in-app browser, as DeviceDetector::setClientHints does.
func facebookAppHints(ua string, ch *clienthints.ClientHints, scan *common.Scan) *clienthints.ClientHints {
	if ch != nil && ch.GetApp() != "" || !strings.Contains(scan.Lower(ua), "fbab/") {
		return ch
	}
	if m := facebookApp.FindStringSubmatch(ua); m != nil {
		return clienthints.Factory(map[string]any{"x-requested-with": m[1]})
	}
	return ch
}

// detectDevice tries to detect the device type from device-specific parsers.
// PHP order: HbbTv, ShellTv, Notebook, Console, CarBrowser, Camera, PortableMediaPlayer, Mobile
func (d *DeviceDetector) detectDevice(result *ParseResult, ua string, scan *common.Scan) {
	// Without a model from client hints, desktop and reduced Android user agents
	// name no device, so the rules are not matched against them.
	hasModel := result.clientHints != nil && result.clientHints.GetModel() != ""
	matchRules := hasModel || !mobile.HasDesktopFragment(ua) && !mobile.HasClientHintsFragment(ua)

	// 1. Try HbbTv (returns TV type if detected)
	if scan.MayContain(ua, "hbbtv/", "smarttva/") {
		if match := d.hbbtvFactory.NewParser(ua).Parse(); match != nil {
			result.device = DeviceTypeTV
			if !matchRules {
				return
			}
			if m := d.televisions.NewParser(ua, mobile.WithClientHints(result.clientHints)).ParseWithScan(scan); m != nil {
				result.brand, result.model = m.Brand, m.Model
				if t := DeviceTypeFromString(m.Type); t != DeviceTypeUnknown {
					result.device = t
				}
			}
			return
		}
	}

	// 2. Try ShellTv (returns TV type if detected)
	if scan.MayContain(ua, "shell", "tclwebkit") {
		if match := d.shelltvFactory.NewParser(ua).Parse(); match != nil {
			result.device = DeviceTypeTV
			if !matchRules {
				return
			}
			if m := d.shells.NewParser(ua, mobile.WithClientHints(result.clientHints)).ParseWithScan(scan); m != nil {
				result.brand, result.model = m.Brand, m.Model
			}
			return
		}
	}

	if !matchRules {
		return
	}

	// 3. Try notebook
	if scan.MayContain(ua, "fbmd/") {
		if match := d.notebookFactory.NewParser(ua).ParseWithScan(scan); match != nil {
			result.device = DeviceTypeFromString(match.Type)
			result.brand = match.Brand
			result.model = match.Model
			return
		}
	}

	// 4. Try console
	if match := d.consoleFactory.NewParser(ua).ParseWithScan(scan); match != nil {
		result.device = DeviceTypeFromString(match.Type)
		result.brand = match.Brand
		result.model = match.Model
		return
	}

	// 5. Try car browser
	if match := d.carFactory.NewParser(ua).ParseWithScan(scan); match != nil {
		result.device = DeviceTypeFromString(match.Type)
		result.brand = match.Brand
		result.model = match.Model
		return
	}

	// 6. Try camera
	if match := d.cameraFactory.NewParser(ua).ParseWithScan(scan); match != nil {
		result.device = DeviceTypeFromString(match.Type)
		result.brand = match.Brand
		result.model = match.Model
		return
	}

	// 7. Portable media players take precedence over mobile phones.
	if m := d.players.NewParser(ua, mobile.WithClientHints(result.clientHints)).ParseWithScan(scan); m != nil {
		result.device = DeviceTypeFromString(m.Type)
		result.brand, result.model = m.Brand, m.Model
		return
	}

	// 8. Mobile - handles smartphones, tablets, phablets, feature phones
	if m := d.mobileFactory.NewParser(ua, mobile.WithClientHints(result.clientHints)).ParseWithScan(scan); m != nil {
		result.device = DeviceTypeFromString(m.Type)
		result.brand, result.model = m.Brand, m.Model
		return
	}

	// 9. Try to detect device type from client hints form factors
	if hasModel {
		if deviceType := detectDeviceTypeFromFormFactors(result.clientHints.GetFormFactors()); deviceType != DeviceTypeUnknown {
			result.device = deviceType
			// Model from client hints
			if model := result.clientHints.GetModel(); model != "" {
				result.model = model
			}
			return
		}

		// If we have a model from client hints but no device type yet, set the model
		if model := result.clientHints.GetModel(); model != "" {
			result.model = model
		}
	}
}

// detectDeviceTypeFromFormFactors determines device type based on client hints form factors.
// Priority (highest to lowest):
// 1. Watch → WEARABLE
// 2. Xr (VR/AR) → WEARABLE
// 3. Automotive → CAR_BROWSER
// 4. Mobile → SMARTPHONE (even if combined with Desktop/Tablet)
// 5. EInk → TABLET (e-readers)
// 6. Tablet → TABLET
func detectDeviceTypeFromFormFactors(formFactors []string) DeviceType {
	if len(formFactors) == 0 {
		return DeviceTypeUnknown
	}

	hasWatch := false
	hasXr := false
	hasAutomotive := false
	hasMobile := false
	hasEink := false
	hasTablet := false

	for _, factor := range formFactors {
		switch factor {
		case "watch":
			hasWatch = true
		case "xr":
			hasXr = true
		case "automotive":
			hasAutomotive = true
		case "mobile":
			hasMobile = true
		case "eink":
			hasEink = true
		case "tablet":
			hasTablet = true
		}
	}

	// Priority order matching PHP behavior
	if hasWatch {
		return DeviceTypeWearable
	}
	if hasXr {
		return DeviceTypeWearable
	}
	if hasAutomotive {
		return DeviceTypeCarBrowser
	}
	if hasMobile {
		return DeviceTypeSmartphone
	}
	if hasEink {
		return DeviceTypeTablet
	}
	if hasTablet {
		return DeviceTypeTablet
	}

	return DeviceTypeUnknown
}

var feedReaderGateTokens = []string{
	"feed",
	"rss",
	"newsblur",
	"inoreader",
	"feedly",
	"feeder",
	"reeder/",
	"goodpods/",
}

var mobileAppGateTokens = []string{
	"amazon;aft",
	"aliapp(",
	"cfnetwork/",
	" okhttp",
	" okhttp/",
	"dalvik/",
	"fban/",
	"fbios/",
	"micromessenger/",
	"fb_iab",
	"instagram",
	"instabridge/",
	"line/",
	"gsa/",
	"whatsapp/",
	"pandora/",
	"tivimate/",
	"podkast",
	"podkicker",
	"player fm",
	";appver:",
	"microsoft office word/",
	"ns/",
	"yjapp-",
	"; wv",
	" wv)",
}

var mediaPlayerGateTokens = []string{
	"vlc",
	"mediaplayer",
	"mpv",
	"foobar2000",
	"player/",
	"itunes",
	"substream/",
}

var pimGateTokens = []string{
	"outlook",
	"thunderbird",
	"evolution",
	"mailspring",
	"lotus-notes",
	"kontact",
	"spicebird/",
}

var libraryGateTokens = []string{
	"curl/",
	"wget/",
	"python-requests",
	"go-http-client",
	"okhttp",
	"guzzlehttp",
	"apache-httpclient",
	"postmanruntime",
	"java/",
	"libwww-perl",
	"safariviewservice/",
}

func containsAnyLower(uaLower string, tokens []string) bool {
	for _, token := range tokens {
		if strings.Contains(uaLower, token) {
			return true
		}
	}
	return false
}

func shouldTryFeedReaderParser(uaLower string) bool {
	return containsAnyLower(uaLower, feedReaderGateTokens)
}

func shouldTryMobileAppParser(uaLower, appID string) bool {
	if appID != "" {
		return true
	}
	return containsAnyLower(uaLower, mobileAppGateTokens)
}

func shouldTryMediaPlayerParser(uaLower string) bool {
	return containsAnyLower(uaLower, mediaPlayerGateTokens)
}

func shouldTryPIMParser(uaLower string) bool {
	return containsAnyLower(uaLower, pimGateTokens)
}

func shouldTryLibraryParser(uaLower string) bool {
	return containsAnyLower(uaLower, libraryGateTokens)
}

func (r *ParseResult) recordClientParserAttempt(name string) {
	if counter := r.stats.counter(name); counter != nil {
		counter.Attempts++
	}
}

func (r *ParseResult) recordClientParserSuccess(name string) {
	if counter := r.stats.counter(name); counter != nil {
		counter.Successes++
	}
}

func setSimpleClientMatch(result *ParseResult, clientType, name, version string) {
	result.client = &ClientMatch{
		Type:    clientType,
		Name:    name,
		Version: version,
	}
}

func (d *DeviceDetector) tryParseBrowser(result *ParseResult, ua string, ch *clienthints.ClientHints, scan *common.Scan) {
	result.recordClientParserAttempt(ClientParserBrowser)
	var browserMatch *browser.Match
	if ch != nil {
		browserMatch = d.browserFactory.NewParser(ua, browser.WithClientHints(ch)).ParseWithScan(scan)
	} else {
		browserMatch = d.browserFactory.NewParser(ua).ParseWithScan(scan)
	}
	if browserMatch != nil {
		result.recordClientParserSuccess(ClientParserBrowser)
		result.client = &ClientMatch{
			Type:          browserMatch.Type,
			Name:          browserMatch.Name,
			Version:       browserMatch.Version,
			Engine:        browserMatch.Engine,
			EngineVersion: browserMatch.EngineVersion,
			Family:        browserMatch.Family,
		}
	}
}

// parseClient tries all client parsers in PHP order.
// PHP order: FeedReader, MobileApp, MediaPlayer, PIM, Browser, Library
func (d *DeviceDetector) parseClient(result *ParseResult, ua string, ch *clienthints.ClientHints, scan *common.Scan) {
	uaLower := scan.Lower(ua)
	appID := ""
	useExactShortcuts := d.clientParserGating != ClientParserGatingDisabled
	useHeuristicGates := d.clientParserGating == ClientParserGatingFull
	if ch != nil {
		appID = strings.TrimSpace(ch.GetApp())
	}

	browserShortcut := false
	if useExactShortcuts && appID != "" {
		if d.browserHints.GetBrowserName(appID) != "" {
			browserShortcut = true
		} else if appName := d.mobileAppHints.GetAppName(appID); appName != "" {
			result.recordClientParserAttempt(ClientParserMobileApp)
			result.recordClientParserSuccess(ClientParserMobileApp)
			// App hints override conflicting UA names, but retain a matching version.
			version := ""
			if m := d.mobileAppFactory.NewParser(ua).ParseWithScan(scan); m != nil && m.Name == appName {
				version = m.Version
			}
			setSimpleClientMatch(result, "mobile app", appName, version)
			return
		}
	}

	if !browserShortcut {
		// 1. Try FeedReader
		if !useHeuristicGates || shouldTryFeedReaderParser(uaLower) {
			result.recordClientParserAttempt(ClientParserFeedReader)
			if match := d.feedReaderFactory.NewParser(ua).ParseWithScan(scan); match != nil {
				result.recordClientParserSuccess(ClientParserFeedReader)
				setSimpleClientMatch(result, match.Type, match.Name, match.Version)
				return
			}
		}

		// 2. Try MobileApp
		if !useHeuristicGates || shouldTryMobileAppParser(uaLower, appID) {
			result.recordClientParserAttempt(ClientParserMobileApp)
			if match := d.mobileAppFactory.NewParser(ua).ParseWithScan(scan); match != nil {
				result.recordClientParserSuccess(ClientParserMobileApp)
				setSimpleClientMatch(result, match.Type, match.Name, match.Version)
				return
			}
		}

		// 3. Try MediaPlayer
		if !useHeuristicGates || shouldTryMediaPlayerParser(uaLower) {
			result.recordClientParserAttempt(ClientParserMediaPlayer)
			if match := d.mediaPlayerFactory.NewParser(ua).ParseWithScan(scan); match != nil {
				result.recordClientParserSuccess(ClientParserMediaPlayer)
				setSimpleClientMatch(result, match.Type, match.Name, match.Version)
				return
			}
		}

		// 4. Try PIM
		if !useHeuristicGates || shouldTryPIMParser(uaLower) {
			result.recordClientParserAttempt(ClientParserPIM)
			if match := d.pimFactory.NewParser(ua).ParseWithScan(scan); match != nil {
				result.recordClientParserSuccess(ClientParserPIM)
				setSimpleClientMatch(result, match.Type, match.Name, match.Version)
				return
			}
		}
	}

	// 5. Try Browser (with client hints support)
	d.tryParseBrowser(result, ua, ch, scan)
	if result.client != nil {
		return
	}

	// 6. Try Library
	if !useHeuristicGates || shouldTryLibraryParser(uaLower) {
		result.recordClientParserAttempt(ClientParserLibrary)
		if match := d.libraryFactory.NewParser(ua).ParseWithScan(scan); match != nil {
			result.recordClientParserSuccess(ClientParserLibrary)
			setSimpleClientMatch(result, match.Type, match.Name, match.Version)
			return
		}
	}
}

// IsBot returns true if the user agent is a bot.
func (r *ParseResult) IsBot() bool {
	return r.bot != nil
}

// IsMobile returns true if the device is mobile.
// PHP logic: !bot && (mobile device types OR mobile-only browser OR (!desktop && known OS))
func (r *ParseResult) IsMobile() bool {
	// Bots can also send client hints
	if r.IsBot() {
		return false
	}

	// Client hints indicate mobile
	if r.clientHints != nil && r.clientHints.IsMobile() {
		return true
	}

	// Mobile device types
	switch r.device {
	case DeviceTypeFeaturePhone, DeviceTypeSmartphone, DeviceTypeTablet,
		DeviceTypePhablet, DeviceTypeCamera, DeviceTypePortableMediaPlayer:
		return true
	}

	// Non-mobile device types
	switch r.device {
	case DeviceTypeTV, DeviceTypeSmartDisplay, DeviceTypeConsole:
		return false
	}

	// Check for mobile-only browser
	if r.usesMobileBrowser() {
		return true
	}

	// If no OS detected, not mobile
	if r.os == nil || r.os.Name == "" {
		return false
	}

	return !r.IsDesktop()
}

// IsDesktop returns true if the device is a desktop.
func (r *ParseResult) IsDesktop() bool {
	if r.os == nil || r.os.Name == "" {
		return false
	}

	// Mobile-only browser means not desktop
	if r.usesMobileBrowser() {
		return false
	}

	return operatingsystem.IsDesktopOs(r.os.Name)
}

// IsTablet returns true if the device is a tablet.
func (r *ParseResult) IsTablet() bool {
	return r.device == DeviceTypeTablet
}

// IsTV returns true if the device is a TV.
func (r *ParseResult) IsTV() bool {
	return r.device == DeviceTypeTV
}

// IsWearable returns true if the device is a wearable.
func (r *ParseResult) IsWearable() bool {
	return r.device == DeviceTypeWearable
}

// usesMobileBrowser checks if the client is a mobile-only browser.
func (r *ParseResult) usesMobileBrowser() bool {
	if r.client == nil {
		return false
	}
	if r.client.Type != "browser" {
		return false
	}
	return browser.IsMobileOnlyBrowser(r.client.Name)
}

// GetBot returns the bot info if detected.
func (r *ParseResult) GetBot() *bots.BotMatch {
	return r.bot
}

// GetClient returns the client info.
func (r *ParseResult) GetClient() *ClientMatch {
	return r.client
}

// GetClientParserStats returns per-parser client parsing counters for this parse.
func (r *ParseResult) GetClientParserStats() ClientParserStats {
	return r.stats
}

// GetOS returns the OS info.
func (r *ParseResult) GetOS() *operatingsystem.Match {
	return r.os
}

// GetDevice returns the device type.
func (r *ParseResult) GetDevice() DeviceType {
	return r.device
}

// GetBrand returns the device brand.
func (r *ParseResult) GetBrand() string {
	return r.brand
}

// GetModel returns the device model.
func (r *ParseResult) GetModel() string {
	return r.model
}

// GetFullInfo returns the complete detection result matching PHP's getInfoFromUserAgent() output.
// This includes user_agent, os, client, device, os_family, and browser_family.
func (r *ParseResult) GetFullInfo() *FullInfo {
	info := &FullInfo{
		UserAgent: r.userAgent,
	}

	// OS info
	if r.os != nil {
		info.OS = &FullInfoOS{
			Name:     r.os.Name,
			Version:  r.os.Version,
			Platform: r.os.Platform,
		}
		info.OSFamily = r.os.Family
		if info.OSFamily == "" {
			info.OSFamily = "Unknown"
		}
	} else {
		info.OS = &FullInfoOS{}
		info.OSFamily = "Unknown"
	}

	// Client info
	if r.client != nil {
		info.Client = &FullInfoClient{
			Type:          r.client.Type,
			Name:          r.client.Name,
			Version:       r.client.Version,
			Engine:        r.client.Engine,
			EngineVersion: r.client.EngineVersion,
		}
		// Browser family: only set if client is a browser with a family
		if r.client.Type == "browser" && r.client.Family != "" {
			info.BrowserFamily = r.client.Family
		} else {
			info.BrowserFamily = "Unknown"
		}
	} else {
		info.Client = &FullInfoClient{}
		info.BrowserFamily = "Unknown"
	}

	// Device info
	// PHP infers device type "desktop" when no explicit device was detected but OS indicates desktop
	deviceType := DeviceTypeNames[r.device]
	if deviceType == "" && r.IsDesktop() {
		deviceType = "desktop"
	}
	info.Device = &FullInfoDevice{
		Type:  deviceType,
		Brand: r.brand,
		Model: r.model,
	}

	return info
}

// GetInfoFromUserAgent is a convenience function matching PHP's DeviceDetector::getInfoFromUserAgent().
// It creates a DeviceDetector, parses the UA, and returns the full info structure.
func GetInfoFromUserAgent(dd *DeviceDetector, ua string, ch *clienthints.ClientHints) *FullInfo {
	result := dd.Parse(ua, ch)
	return result.GetFullInfo()
}
