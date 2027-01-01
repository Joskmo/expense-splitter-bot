package miniapp

type MiniUser struct {
	ID       int64
	Name     string
	Language string
}

type MiniInput struct {
	Action    string     `json:"action"`
	EventID   string     `json:"eventId,omitempty"`
	Number    int        `json:"number,omitempty"`
	Version   int        `json:"version,omitempty"`
	DraftID   string     `json:"draftId,omitempty"`
	Title     string     `json:"title,omitempty"`
	Currency  string     `json:"currency,omitempty"`
	Name      string     `json:"name,omitempty"`
	Member    int        `json:"member,omitempty"`
	Sponsor   int        `json:"sponsor,omitempty"`
	Days      int        `json:"days,omitempty"`
	Amount    int64      `json:"amount,omitempty"`
	Comment   string     `json:"comment,omitempty"`
	Lines     []MiniLine `json:"lines,omitempty"`
	QR        string     `json:"qr,omitempty"`
	Image     string     `json:"image,omitempty"`
	RequestID string     `json:"requestId,omitempty"`
	Token     string     `json:"token,omitempty"`
	Account   int64      `json:"account,omitempty"`
}

type MiniOutput struct {
	Language          string        `json:"language"`
	CanCreate         bool          `json:"canCreate"`
	Events            []MiniSummary `json:"events"`
	Event             *MiniEvent    `json:"event,omitempty"`
	Draft             *MiniDraft    `json:"draft,omitempty"`
	Invite            string        `json:"invite,omitempty"`
	Saved             bool          `json:"saved,omitempty"`
	SuggestedCurrency string        `json:"suggestedCurrency"`
	Admin             bool          `json:"admin,omitempty"`
	Accounts          []MiniAccount `json:"accounts,omitzero"`
	Capacity          int           `json:"capacity,omitempty"`
}

type MiniAccount struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Blocked   bool   `json:"blocked"`
	Guest     bool   `json:"guest"`
	Requested bool   `json:"requested"`
}

type MiniSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Currency string `json:"currency"`
	Scale    int    `json:"scale"`
	Total    int64  `json:"total"`
	Balance  int64  `json:"balance"`
	People   int    `json:"people"`
	Owner    bool   `json:"owner"`
}

type MiniEvent struct {
	MiniSummary
	Me        int            `json:"me"`
	Days      int            `json:"days"`
	Token     string         `json:"token"`
	Members   []MiniMember   `json:"members"`
	Expenses  []MiniExpense  `json:"expenses"`
	Transfers []MiniTransfer `json:"transfers"`
}

type MiniMember struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Sponsor int    `json:"sponsor"`
	Active  bool   `json:"active"`
	Linked  bool   `json:"linked"`
	Paid    int64  `json:"paid"`
	Share   int64  `json:"share"`
	Balance int64  `json:"balance"`
}

type MiniExpense struct {
	Number  int        `json:"number"`
	Version int        `json:"version"`
	Amount  int64      `json:"amount"`
	Comment string     `json:"comment"`
	Payer   int        `json:"payer"`
	Created string     `json:"created"`
	Deleted bool       `json:"deleted"`
	Receipt bool       `json:"receipt"`
	Mine    bool       `json:"mine"`
	Items   []MiniLine `json:"items"`
	Share   int64      `json:"share"`
}

type MiniTransfer struct {
	From   int   `json:"from"`
	To     int   `json:"to"`
	Amount int64 `json:"amount"`
}

type MiniDraft struct {
	ID      string     `json:"id"`
	Number  int        `json:"number"`
	Version int        `json:"version"`
	Comment string     `json:"comment"`
	Lines   []MiniLine `json:"lines"`
	Seats   []int      `json:"seats"`
	Token   string     `json:"token"`
}

type MiniLine struct {
	Name     string `json:"name"`
	Amount   int64  `json:"amount"`
	Quantity int    `json:"quantity"`
	Kept     int    `json:"kept"`
	Targets  []int  `json:"targets"`
}

type MiniError string

func (e MiniError) Error() string { return string(e) }
