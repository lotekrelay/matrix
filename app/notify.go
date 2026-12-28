package app

// NotifyUrgency selects the urgency hint for terminal desktop notifications.
type NotifyUrgency uint8

// Notification urgency levels.
const (
	NotifyNormal   NotifyUrgency = iota // Normal priority.
	NotifyLow                           // Low priority.
	NotifyCritical                      // Critical priority.
)

// Notification describes a desktop notification sent through [Root.Notify].
type Notification struct {
	Title             string        // Short heading text.
	Body              string        // Message body text.
	Urgency           NotifyUrgency // Urgency hint for supporting terminals.
	OnlyWhenUnfocused bool          // Suppress delivery while the terminal window holds OS focus.
}
