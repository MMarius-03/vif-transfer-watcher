package model

type FileType int

const (
	TypeUnknown FileType = iota
	TypeTransfer
	TypeTrasabilitate
)

func (t FileType) String() string {
	switch t {
	case TypeTransfer:
		return "transfer"
	case TypeTrasabilitate:
		return "trasabilitate"
	default:
		return "unknown"
	}
}

type TransferLine struct {
	Articol       string
	Denumire      string
	Lot           string
	LotSamcom     string
	KgTransfer    float64
	BucTransfer   float64
	Transportator string
}

type TransferBlock struct {
	DataTransfer string
	OraTransfer  string
	TipTransfer  string
	Responsabil  string
	Lines        []TransferLine
	TotalKg      float64
	TotalBuc     float64
}

type TransferReport struct {
	SourcePath   string
	TipCod       string
	DataInceput  string
	DataSfarsit  string
	Responsabil  string
	Blocks       []TransferBlock
	TotalKg      float64
	TotalBuc     float64
	FooterDate   string
	FooterTime   string
	OriginalRows int
}

func (r TransferReport) LineCount() int {
	n := 0
	for _, block := range r.Blocks {
		n += len(block.Lines)
	}
	return n
}

type TrasabilitateLine struct {
	NrAbator  int
	Lot       string
	LotSamcom string
	KgReala   float64
	Categorie string
	DataAbat  string
}

type TrasabilitateReport struct {
	SourcePaths []string
	Lines       []TrasabilitateLine
}

type ResultLine struct {
	TransferLine
	NrAbator  int
	DataAbat  string
	Categorie string
	Status    string
}

type ResultBlock struct {
	DataTransfer string
	OraTransfer  string
	TipTransfer  string
	Responsabil  string
	Lines        []ResultLine
	TotalKg      float64
	TotalBuc     float64
	OKCount      int
	MissingCount int
}

type ResultReport struct {
	Transfer     TransferReport
	Blocks       []ResultBlock
	TotalKg      float64
	TotalBuc     float64
	OKCount      int
	MissingCount int
}
