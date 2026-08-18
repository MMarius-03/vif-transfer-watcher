package model

type FileType int

const (
	TypeUnknown FileType = iota
	TypeTransfer
	TypeTrasabilitate
	TypePret
)

func (t FileType) String() string {
	switch t {
	case TypeTransfer:
		return "transfer"
	case TypeTrasabilitate:
		return "trasabilitate"
	case TypePret:
		return "pret"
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
	NrAbator    int
	Lot         string
	LotSamcom   string
	Varsta      string
	Rasa        string
	NrMatricol  string
	Clasificare string
	Sex         string
	KgReala     float64
	Categorie   string
	DataAbat    string
}

type TrasabilitateReport struct {
	SourcePaths []string
	Lines       []TrasabilitateLine
}

type PriceLine struct {
	Lot            string
	Dep            string
	KgStoc         float64
	CostRaw        float64
	CostNormalized float64
	DataPret       string
}

type PriceReport struct {
	SourcePath   string
	SourcePaths  []string
	Format       string
	DataInceput  string
	DataSfarsit  string
	DataStocului string
	Articol      string
	Lines        []PriceLine
	DeclaredRows int
}

type PriceResultLine struct {
	TrasabilitateLine
	PretLeiKg *float64
	Valoare   *float64
	Status    string
}

type PriceDaySummary struct {
	DataAbat          string
	Lines             []PriceResultLine
	TotalCarcase      int
	EvaluatedCount    int
	MissingPriceCount int
	TotalKg           float64
	EvaluatedKg       float64
	TotalValue        float64
	AverageWeight     float64
	WeightedPrice     float64
}

type PriceResultReport struct {
	Trace        TrasabilitateReport
	Price        PriceReport
	Lines        []PriceResultLine
	Days         []PriceDaySummary
	TotalCarcase int
	Evaluated    int
	Missing      int
	TotalKg      float64
	EvaluatedKg  float64
	TotalValue   float64
}

type ResultLine struct {
	TransferLine
	NrAbator    int
	DataAbat    string
	Categorie   string
	Varsta      string
	Rasa        string
	NrMatricol  string
	Clasificare string
	Sex         string
	PretLeiKg   *float64
	Valoare     *float64
	Status      string
	PriceStatus string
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
	PricedCount  int
	MissingPrice int
	PricedKg     float64
	TotalValue   float64
}

type ResultReport struct {
	Transfer     TransferReport
	Blocks       []ResultBlock
	TotalKg      float64
	TotalBuc     float64
	OKCount      int
	MissingCount int
	PricedCount  int
	MissingPrice int
	PricedKg     float64
	TotalValue   float64
	Price        PriceReport
}
