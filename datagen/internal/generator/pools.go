package generator

import (
	"fmt"
	"math"
	"math/rand"
)

type User struct {
	VPA      string
	Bank     string
	HomeCity string
	Device   string
}

type Merchant struct {
	VPA      string
	Bank     string
	Category string
	City     string
	Area     string
	Lat      float64
	Lon      float64
}

// Bank weights are skewed to roughly match public UPI remitter-bank share.
// Weights don't need to sum to 1; weightedPick normalises at use time.
var bankWeights = []weighted[string]{
	{"HDFC", 14}, {"ICICI", 12}, {"SBI", 18}, {"AXIS", 9},
	{"KOTAK", 6}, {"YES", 4}, {"IDFC", 3}, {"PNB", 5},
	{"BOB", 4}, {"CANARA", 3}, {"INDUSIND", 3}, {"FEDERAL", 2},
	{"RBL", 2}, {"PAYTM", 8}, {"AIRTEL", 4}, {"FINO", 2}, {"JIO", 1},
}

// Real VPAs use bank-specific handles — keep the mix natural.
var bankHandles = map[string][]string{
	"HDFC":     {"okhdfcbank", "hdfcbank"},
	"ICICI":    {"okicici", "icici"},
	"SBI":      {"oksbi", "sbi"},
	"AXIS":     {"okaxis", "axl", "axisbank"},
	"KOTAK":    {"kotak", "kmbl"},
	"YES":      {"ybl", "yesbank"},
	"IDFC":     {"idfcbank", "idfc"},
	"PNB":      {"pnb"},
	"BOB":      {"barodampay", "bob"},
	"CANARA":   {"cnrb"},
	"INDUSIND": {"indus", "indusind"},
	"FEDERAL":  {"fbl", "federal"},
	"RBL":      {"rbl"},
	"PAYTM":    {"paytm", "ptaxis", "ptsbi", "ptyes"},
	"AIRTEL":   {"airtel"},
	"FINO":     {"fino"},
	"JIO":      {"jio"},
}

type cityInfo struct {
	name  string
	areas []areaInfo
}

type areaInfo struct {
	name string
	lat  float64
	lon  float64
}

var cityWeights = []weighted[cityInfo]{
	{cityInfo{"Bengaluru", []areaInfo{
		{"Koramangala", 12.9352, 77.6245},
		{"Indiranagar", 12.9719, 77.6412},
		{"Whitefield", 12.9698, 77.7500},
		{"Jayanagar", 12.9250, 77.5938},
		{"HSR Layout", 12.9116, 77.6474},
		{"Marathahalli", 12.9592, 77.6974},
	}}, 16},
	{cityInfo{"Mumbai", []areaInfo{
		{"Andheri", 19.1197, 72.8464},
		{"Bandra", 19.0596, 72.8295},
		{"Powai", 19.1197, 72.9050},
		{"Dadar", 19.0176, 72.8562},
		{"Thane", 19.2183, 72.9781},
	}}, 15},
	{cityInfo{"Delhi", []areaInfo{
		{"Connaught Place", 28.6315, 77.2167},
		{"Saket", 28.5245, 77.2066},
		{"Dwarka", 28.5921, 77.0460},
		{"Rohini", 28.7434, 77.0670},
	}}, 14},
	{cityInfo{"Hyderabad", []areaInfo{
		{"Gachibowli", 17.4401, 78.3489},
		{"Hitech City", 17.4435, 78.3772},
		{"Banjara Hills", 17.4065, 78.4497},
	}}, 9},
	{cityInfo{"Pune", []areaInfo{
		{"Koregaon Park", 18.5362, 73.8958},
		{"Hinjewadi", 18.5913, 73.7389},
		{"Baner", 18.5590, 73.7868},
	}}, 8},
	{cityInfo{"Chennai", []areaInfo{
		{"T. Nagar", 13.0418, 80.2337},
		{"Velachery", 12.9756, 80.2207},
		{"OMR", 12.8996, 80.2275},
	}}, 8},
	{cityInfo{"Kolkata", []areaInfo{{"Park Street", 22.5530, 88.3517}}}, 5},
	{cityInfo{"Ahmedabad", []areaInfo{{"Satellite", 23.0318, 72.5291}}}, 4},
	{cityInfo{"Jaipur", []areaInfo{{"Malviya Nagar", 26.8566, 75.8072}}}, 3},
	{cityInfo{"Lucknow", []areaInfo{{"Gomti Nagar", 26.8590, 80.9928}}}, 2},
	{cityInfo{"Chandigarh", []areaInfo{{"Sector 17", 30.7410, 76.7801}}}, 2},
	{cityInfo{"Kochi", []areaInfo{{"MG Road", 9.9791, 76.2842}}}, 2},
	{cityInfo{"Indore", []areaInfo{{"Vijay Nagar", 22.7533, 75.8937}}}, 2},
	{cityInfo{"Bhubaneswar", []areaInfo{{"Patia", 20.3540, 85.8194}}}, 1},
	{cityInfo{"Guwahati", []areaInfo{{"Dispur", 26.1433, 91.7898}}}, 1},
	{cityInfo{"Patna", []areaInfo{{"Boring Road", 25.6093, 85.1235}}}, 1},
	{cityInfo{"Dehradun", []areaInfo{{"Rajpur Road", 30.3572, 78.0660}}}, 1},
	{cityInfo{"Visakhapatnam", []areaInfo{{"MVP Colony", 17.7394, 83.3234}}}, 1},
}

var merchantCategoryWeights = []weighted[string]{
	{"P2P", 42}, {"FOOD", 14}, {"GROCERY", 10}, {"FUEL", 6},
	{"UTILITIES", 6}, {"MOBILE_RECHARGE", 5}, {"ECOMMERCE", 5},
	{"TRANSPORT", 4}, {"ENTERTAINMENT", 3}, {"HEALTH", 2},
	{"EDUCATION", 2}, {"TRAVEL", 1},
}

var deviceWeights = []weighted[string]{
	{"ANDROID", 93},
	{"iOS", 7},
}

// First-name / last-name pools are small on purpose — real VPAs repeat common
// first names heavily. Combined with a numeric suffix to build ~100k unique VPAs.
var firstNames = []string{
	"rahul", "priya", "amit", "sneha", "vikram", "anjali", "rohit", "pooja",
	"arjun", "kavya", "karthik", "meera", "siddharth", "ritu", "nikhil", "divya",
	"ankit", "shreya", "rajesh", "neha", "vishal", "swathi", "varun", "preeti",
	"aditya", "ishita", "sourav", "tanvi", "harsh", "lakshmi", "manish", "ananya",
	"ravi", "suman", "aakash", "deepa", "sanjay", "geeta", "prakash", "leela",
}
var lastNames = []string{
	"kumar", "sharma", "patel", "reddy", "iyer", "nair", "rao", "menon",
	"gupta", "singh", "verma", "malhotra", "bhat", "das", "mukherjee", "chatterjee",
	"desai", "shetty", "pillai", "khan",
}

var merchantNames = []string{
	"chaicafe", "zomato.order", "swiggy.bolt", "bigbasket", "dunzo",
	"metroride", "ola.cabs", "rapido.ride", "irctc.book", "makemytrip",
	"bookmyshow", "netflix.sub", "hotstar.premium", "amazon.buy", "flipkart.shop",
	"tatacliq", "myntra.store", "nykaa.beauty", "pharmeasy.rx", "1mg.meds",
	"apollo247", "practo.appt", "byjus.edu", "unacademy.sub", "udemy.course",
	"airtel.bill", "jio.recharge", "tataplay.dth", "bescom.elec", "bmc.water",
	"indianoil.fuel", "hpcl.pump", "bpcl.gas", "dominos.pizza", "kfc.food",
	"mcd.meal", "cafecoffeeday", "starbucks.in", "chaayos", "licbill",
	"hdfclife.pay", "iciciprulife", "paytmstore", "phonepe.mall",
}

// Pools holds the pre-generated static data we sample from at runtime.
// Building these once up front keeps Generate() pointer-allocation-free.
type Pools struct {
	Users     []User
	Merchants []Merchant
	// Power-law CDFs so ~10% of the pool drives ~60% of the txns.
	userCDF     []float64
	merchantCDF []float64
}

// BuildPools creates the static user + merchant pools. At ~100k users /
// ~20k merchants this weighs ~40MB of heap, which is fine for a datagen.
func BuildPools(r *rand.Rand, nUsers, nMerchants int) *Pools {
	users := make([]User, nUsers)
	for i := 0; i < nUsers; i++ {
		bank := weightedPick(r, bankWeights)
		handles := bankHandles[bank]
		handle := handles[r.Intn(len(handles))]
		first := firstNames[r.Intn(len(firstNames))]
		last := lastNames[r.Intn(len(lastNames))]
		vpa := fmt.Sprintf("%s.%s%d@%s", first, last, 100+r.Intn(9900), handle)
		city := weightedPick(r, cityWeights).name
		device := weightedPick(r, deviceWeights)
		users[i] = User{VPA: vpa, Bank: bank, HomeCity: city, Device: device}
	}

	merchants := make([]Merchant, nMerchants)
	for i := 0; i < nMerchants; i++ {
		bank := weightedPick(r, bankWeights)
		handles := bankHandles[bank]
		handle := handles[r.Intn(len(handles))]
		name := merchantNames[r.Intn(len(merchantNames))]
		vpa := fmt.Sprintf("%s%d@%s", name, r.Intn(9999), handle)
		city := weightedPick(r, cityWeights)
		area := city.areas[r.Intn(len(city.areas))]
		cat := weightedPick(r, merchantCategoryWeights)
		lat := area.lat + (r.Float64()-0.5)*0.02
		lon := area.lon + (r.Float64()-0.5)*0.02
		merchants[i] = Merchant{
			VPA:      vpa,
			Bank:     bank,
			Category: cat,
			City:     city.name,
			Area:     area.name,
			Lat:      lat,
			Lon:      lon,
		}
	}

	return &Pools{
		Users:       users,
		Merchants:   merchants,
		userCDF:     powerLawCDF(nUsers, 1.2),
		merchantCDF: powerLawCDF(nMerchants, 1.1),
	}
}

// PickUser returns a pool index picked via power-law weighting.
func (p *Pools) PickUser(r *rand.Rand) int {
	return pickCDF(r, p.userCDF)
}

func (p *Pools) PickMerchant(r *rand.Rand) int {
	return pickCDF(r, p.merchantCDF)
}

// powerLawCDF precomputes a cumulative distribution for a ~1/rank^alpha law.
// alpha=1.2 gives a ~Pareto 60/10 shape: the top 10% of ranks absorb ~60% of
// probability mass.
func powerLawCDF(n int, alpha float64) []float64 {
	cdf := make([]float64, n)
	sum := 0.0
	for i := 0; i < n; i++ {
		w := 1.0 / math.Pow(float64(i+1), alpha)
		sum += w
		cdf[i] = sum
	}
	for i := range cdf {
		cdf[i] /= sum
	}
	return cdf
}

// pickCDF returns the smallest index i such that cdf[i] >= u, where u is
// uniform in [0,1). Binary search is ~log(n) and avoids any allocation.
func pickCDF(r *rand.Rand, cdf []float64) int {
	u := r.Float64()
	lo, hi := 0, len(cdf)-1
	for lo < hi {
		mid := (lo + hi) / 2
		if cdf[mid] < u {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}
