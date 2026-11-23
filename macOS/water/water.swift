import Cocoa

// Menu bar app: reminds you to drink water every hour.
// The bottle turns red when a reminder fires; click "I drank some water"
// to confirm and it goes back to normal.
// Click the bottle to see a live countdown to the next reminder.
// Build:  swiftc water.swift -o water
// Run:    ./water    (quit from the bottle menu)

let INTERVAL: TimeInterval = 3600

class WaterApp: NSObject, NSMenuDelegate {
    let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    let countdownItem = NSMenuItem(title: "Next reminder in --:--", action: nil, keyEquivalent: "")
    var nextReminder = Date().addingTimeInterval(INTERVAL)
    var reminderTimer: Timer?
    var menuTimer: Timer?

    override init() {
        super.init()

        let menu = NSMenu()
        menu.delegate = self
        countdownItem.isEnabled = false
        menu.addItem(countdownItem)
        menu.addItem(.separator())
        let drankItem = NSMenuItem(title: "I drank some water 💧", action: #selector(drank), keyEquivalent: "")
        drankItem.target = self
        menu.addItem(drankItem)
        menu.addItem(.separator())
        menu.addItem(withTitle: "Quit", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        statusItem.menu = menu

        let config = NSImage.SymbolConfiguration(pointSize: 16, weight: .regular)
        if let img = NSImage(systemSymbolName: "waterbottle.fill", accessibilityDescription: "water")?
            .withSymbolConfiguration(config) {
            img.isTemplate = true // adapts to light/dark menu bar unless we tint it
            statusItem.button?.image = img
        }

        setOK()
        NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.didWakeNotification, object: nil, queue: .main
        ) { [weak self] _ in
            self?.checkReminder()
        }
        checkReminder()
    }

    func setOK() {
        statusItem.button?.contentTintColor = nil // default menu bar color
    }

    @objc func checkReminder() {
        let now = Date()
        if nextReminder <= now {
            nextReminder = now.addingTimeInterval(INTERVAL)
            remind()
        }

        // Rearm against the wall-clock deadline after wake or a delayed timer.
        reminderTimer?.invalidate()
        let timer = Timer(fireAt: nextReminder, interval: 0, target: self, selector: #selector(checkReminder),
                          userInfo: nil, repeats: false)
        RunLoop.main.add(timer, forMode: .common)
        reminderTimer = timer
    }

    func remind() {
        statusItem.button?.contentTintColor = .systemRed // red until you confirm
        let script = "display notification \"Time to drink water 💧\" with title \"Hydrate\" sound name \"Glass\""
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
        p.arguments = ["-e", script]
        try? p.run()
    }

    @objc func drank() {
        setOK()
    }

    // Tick the countdown once a second while the menu is open. The timer runs in
    // .common mode so it keeps firing during menu tracking, not just idle.
    func menuWillOpen(_ menu: NSMenu) {
        updateCountdown()
        let t = Timer(timeInterval: 1, target: self, selector: #selector(updateCountdown), userInfo: nil, repeats: true)
        RunLoop.current.add(t, forMode: .common)
        menuTimer = t
    }

    func menuDidClose(_ menu: NSMenu) {
        menuTimer?.invalidate()
        menuTimer = nil
    }

    @objc func updateCountdown() {
        if nextReminder <= Date() {
            checkReminder()
        }
        let remaining = max(0, Int(nextReminder.timeIntervalSinceNow.rounded()))
        countdownItem.title = String(format: "Next reminder in %d:%02d", remaining / 60, remaining % 60)
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory) // menu bar only, no dock icon
let controller = WaterApp()
app.run()
