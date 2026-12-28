package pages

import (
	"strings"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

type localizedPolicySection struct {
	Title string
	Copy  string
}

type localizedFAQEntry struct {
	Question string
	Answer   string
}

func localizedShippingCopy(value, language string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	switch supportedCustomerLanguage(language) {
	case "hi":
		return "सामान भारत भर के कारीगर स्टूडियो से सीधे भेजे जाते हैं। पार्सल डिलीवरी का अनुमान वस्तु के वजन और गंतव्य PIN कोड के आधार पर निकाला जाता है।"
	case "te":
		return "వస్తువులు భారతదేశంలోని కళాకారుల స్టూడియోల నుంచి నేరుగా పంపబడతాయి. పార్సెల్ డెలివరీ అంచనా వస్తువు బరువు మరియు గమ్యస్థాన PIN కోడ్ ఆధారంగా లెక్కించబడుతుంది."
	default:
		return "Items ship directly from artisan studios across India. Parcel delivery quotes calculate per craft weight and destination PIN code."
	}
}

func supportedCustomerLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "hi", "te":
		return strings.ToLower(strings.TrimSpace(language))
	default:
		return "en"
	}
}

func policySections(p viewmodels.CustomerPage) []localizedPolicySection {
	language := supportedCustomerLanguage(p.UserLanguage)
	if language == "en" {
		switch p.Route {
		case "/shipping":
			return []localizedPolicySection{{"Domestic delivery", localizedShippingCopy(p.ShippingInformation, language)}, {"Delivery coverage", "Orders are delivered only to serviceable PIN codes within India."}, {"Careful packing", "Fragile objects receive protective packing, while textiles are folded and wrapped to help them arrive ready to enjoy."}}
		case "/size-guide":
			return []localizedPolicySection{{"Sarees and textiles", "Product pages list the fabric, length, width and care instructions. Handmade pieces may carry small variations."}, {"Home and decor", "Check the listed dimensions against the space where the piece will live."}, {"Need help choosing?", "Contact us with the product name and what you are looking for."}}
		case "/terms":
			return []localizedPolicySection{{"Using the marketplace", "Customers provide accurate account details and use the marketplace lawfully. Makers provide honest product information and fulfilment updates."}, {"Craft and product claims", "Listings should describe materials, origin, dimensions and care accurately."}, {"Questions and disputes", "Start with customer care so we can understand the situation and help the relevant parties."}}
		case "/privacy":
			return []localizedPolicySection{{"What we use", "Account, delivery, order and preference information helps us provide the service. Support teams only receive the context they need."}, {"Your profile", "We save your name and phone number as account details. A profile photo is optional and stays private to your signed-in account. You can replace or remove it from Profile."}, {"Account sign-in", "Google Firebase processes Google sign-in for customers and sellers and may also process account email and password sign-in. Your email and sign-in profile name are shared with this identity service. Profile phone numbers, private photos and commerce records remain in our application storage."}, {"Optional browser services", "Browser notifications require your permission and use a private delivery token to send generic account-update notices. You can disable them from Notifications. Optional Firebase performance diagnostics collect technical page, device and network information only after you enable them for a visit; we do not add your name, email, phone or order details to diagnostics."}, {"Account deletion", "Deletion clears your profile phone and photo and removes saved account details. Order, payment and consent history may be retained under the applicable record-retention requirements."}, {"Your choices", "Visit privacy preferences to review communication choices or request access, correction or deletion."}, {"Questions or grievances", "Contact our team with a privacy question and we will route it correctly."}}
		}
		return []localizedPolicySection{{"Start with a story", "Explore categories, browse maker storefronts and choose pieces that feel right for your home or wardrobe."}, {"Shop with confidence", "Product listings include maker information, product details, delivery expectations and care guidance."}, {"Need anything else?", "Read the FAQs or contact our team."}}
	}
	if language == "hi" {
		switch p.Route {
		case "/shipping":
			return []localizedPolicySection{{"घरेलू डिलीवरी", localizedShippingCopy(p.ShippingInformation, language)}, {"डिलीवरी कवरेज", "ऑर्डर केवल भारत के सेवा योग्य PIN कोड पर पहुंचाए जाते हैं।"}, {"सावधानी से पैकिंग", "नाजुक वस्तुओं को सुरक्षित पैक किया जाता है और कपड़ों को इस तरह मोड़ा और लपेटा जाता है कि वे अच्छे से पहुंचें।"}}
		case "/size-guide":
			return []localizedPolicySection{{"साड़ियां और कपड़े", "उत्पाद पेज पर कपड़े, लंबाई, चौड़ाई और देखभाल की जानकारी दी जाती है। हस्तनिर्मित वस्तुओं में छोटे अंतर स्वाभाविक हैं।"}, {"घर और सजावट", "दिए गए माप को उस जगह से मिलाकर देखें जहां वस्तु रखी जाएगी।"}, {"चुनने में सहायता चाहिए?", "उत्पाद का नाम और अपनी जरूरत बताकर हमसे संपर्क करें।"}}
		case "/terms":
			return []localizedPolicySection{{"मार्केटप्लेस का उपयोग", "ग्राहक सही खाता जानकारी देते हैं और मार्केटप्लेस का कानूनी उपयोग करते हैं। कारीगर सही उत्पाद जानकारी और पूर्ति अपडेट देते हैं।"}, {"शिल्प और उत्पाद दावे", "लिस्टिंग में सामग्री, मूल स्थान, माप और देखभाल की जानकारी सही होनी चाहिए।"}, {"प्रश्न और विवाद", "पहले ग्राहक सहायता से संपर्क करें ताकि हम स्थिति समझकर संबंधित पक्षों की मदद कर सकें।"}}
		case "/privacy":
			return []localizedPolicySection{{"हम क्या उपयोग करते हैं", "खाता, डिलीवरी, ऑर्डर और पसंद की जानकारी हमें सेवा देने में मदद करती है। सहायता टीम को केवल आवश्यक संदर्भ मिलता है।"}, {"आपकी प्रोफ़ाइल", "हम आपका नाम और फोन नंबर खाता विवरण के रूप में सहेजते हैं। प्रोफ़ाइल फोटो वैकल्पिक है और आपके साइन-इन खाते तक निजी रहती है। इसे प्रोफ़ाइल से बदल या हटाया जा सकता है।"}, {"खाता साइन-इन", "ग्राहकों और विक्रेताओं के Google साइन-इन के लिए Google Firebase का उपयोग होता है। आपका ईमेल और साइन-इन प्रोफ़ाइल नाम इस पहचान सेवा के साथ साझा होता है; फोन, निजी फोटो और वाणिज्यिक रिकॉर्ड हमारे एप्लिकेशन स्टोरेज में रहते हैं।"}, {"वैकल्पिक ब्राउज़र सेवाएं", "ब्राउज़र नोटिफिकेशन आपकी अनुमति से निजी डिलीवरी टोकन का उपयोग करके सामान्य खाता अपडेट भेजते हैं। इन्हें Notifications से बंद किया जा सकता है। वैकल्पिक तकनीकी डायग्नोस्टिक्स केवल आपकी अनुमति के बाद पेज, डिवाइस और नेटवर्क जानकारी लेते हैं; इनमें आपका नाम, ईमेल, फोन या ऑर्डर विवरण शामिल नहीं किया जाता।"}, {"खाता हटाना", "खाता हटाने पर प्रोफ़ाइल फोन, फोटो और सहेजे गए खाता विवरण हटाए जाते हैं। लागू रिकॉर्ड-रिटेंशन नियमों के अनुसार ऑर्डर, भुगतान और सहमति इतिहास रखा जा सकता है।"}, {"आपके विकल्प", "संचार विकल्प देखने या डेटा एक्सेस, सुधार अथवा हटाने का अनुरोध करने के लिए प्राइवेसी प्राथमिकताएं खोलें।"}, {"प्रश्न या शिकायत", "गोपनीयता से जुड़ा प्रश्न भेजें; हमारी टीम उसे सही स्थान तक पहुंचाएगी।"}}
		}
		return []localizedPolicySection{{"कहानी से शुरुआत करें", "श्रेणियां देखें, कारीगर स्टोरफ्रंट ब्राउज़ करें और अपने घर या पहनावे के लिए पसंद की वस्तुएं चुनें।"}, {"विश्वास के साथ खरीदें", "उत्पाद लिस्टिंग में कारीगर की जानकारी, उत्पाद विवरण, डिलीवरी अपेक्षा और देखभाल मार्गदर्शन मिलता है।"}, {"और सहायता चाहिए?", "FAQs पढ़ें या हमारी टीम से संपर्क करें।"}}
	}
	// Telugu is explicit and reviewed with the same policy meaning as English.
	switch p.Route {
	case "/shipping":
		return []localizedPolicySection{{"దేశీయ డెలివరీ", localizedShippingCopy(p.ShippingInformation, language)}, {"డెలివరీ పరిధి", "ఆర్డర్లు భారతదేశంలోని సేవ అందుబాటులో ఉన్న PIN కోడ్‌లకు మాత్రమే పంపబడతాయి."}, {"జాగ్రత్తగా ప్యాకింగ్", "పగిలే వస్తువులకు రక్షణాత్మక ప్యాకింగ్ చేస్తాము; వస్త్రాలను సురక్షితంగా మడిచి చుట్టి పంపిస్తాము."}}
	case "/size-guide":
		return []localizedPolicySection{{"చీరలు మరియు వస్త్రాలు", "ఉత్పత్తి పేజీల్లో వస్త్రం, పొడవు, వెడల్పు మరియు సంరక్షణ సూచనలు ఉంటాయి. హస్తకళ వస్తువుల్లో చిన్న తేడాలు సహజం."}, {"ఇల్లు మరియు అలంకరణ", "వస్తువు ఉంచే స్థలంతో చూపిన కొలతలను సరిపోల్చి చూడండి."}, {"ఎంపికలో సహాయం కావాలా?", "ఉత్పత్తి పేరు మరియు మీ అవసరాన్ని పంపి మమ్మల్ని సంప్రదించండి."}}
	case "/terms":
		return []localizedPolicySection{{"మార్కెట్‌ప్లేస్ వినియోగం", "కస్టమర్లు సరైన ఖాతా వివరాలు అందించి మార్కెట్‌ప్లేస్‌ను చట్టబద్ధంగా ఉపయోగిస్తారు. కళాకారులు నిజమైన ఉత్పత్తి సమాచారం మరియు పూర్తి చేసే నవీకరణలు అందిస్తారు."}, {"శిల్పం మరియు ఉత్పత్తి వివరాలు", "లిస్టింగ్‌లలో పదార్థాలు, మూలం, కొలతలు మరియు సంరక్షణ వివరాలు సరిగ్గా ఉండాలి."}, {"ప్రశ్నలు మరియు వివాదాలు", "పరిస్థితిని అర్థం చేసుకుని సంబంధిత వారికి సహాయం చేయడానికి ముందుగా కస్టమర్ కేర్‌ను సంప్రదించండి."}}
	case "/privacy":
		return []localizedPolicySection{{"మేము ఉపయోగించే సమాచారం", "ఖాతా, డెలివరీ, ఆర్డర్ మరియు ఎంపికల సమాచారం సేవను అందించడంలో సహాయపడుతుంది. సపోర్ట్ బృందానికి అవసరమైన సందర్భం మాత్రమే అందుతుంది."}, {"మీ ప్రొఫైల్", "మీ పేరు మరియు ఫోన్ నంబర్‌ను ఖాతా వివరాలుగా సేవ్ చేస్తాము. ప్రొఫైల్ ఫోటో ఐచ్ఛికం; అది మీ సైన్-ఇన్ ఖాతాకు మాత్రమే కనిపిస్తుంది. Profile నుంచి మార్చవచ్చు లేదా తొలగించవచ్చు."}, {"ఖాతా సైన్-ఇన్", "కస్టమర్లు మరియు విక్రేతల Google సైన్-ఇన్ కోసం Google Firebase ఉపయోగించబడుతుంది. మీ ఈమెయిల్ మరియు సైన్-ఇన్ పేరు ఈ గుర్తింపు సేవతో పంచబడతాయి; ఫోన్, ప్రైవేట్ ఫోటోలు మరియు వాణిజ్య రికార్డులు మా అప్లికేషన్ స్టోరేజీలో ఉంటాయి."}, {"ఐచ్ఛిక బ్రౌజర్ సేవలు", "బ్రౌజర్ నోటిఫికేషన్‌లు మీ అనుమతితో ప్రైవేట్ డెలివరీ టోకెన్‌ను ఉపయోగించి సాధారణ ఖాతా నవీకరణలు పంపుతాయి. Notifications నుంచి వాటిని ఆపవచ్చు. ఐచ్ఛిక సాంకేతిక డయాగ్నస్టిక్స్ మీ అనుమతి తర్వాత మాత్రమే పేజీ, పరికరం మరియు నెట్‌వర్క్ సమాచారాన్ని సేకరిస్తాయి; పేరు, ఈమెయిల్, ఫోన్ లేదా ఆర్డర్ వివరాలు చేర్చబడవు."}, {"ఖాతా తొలగింపు", "తొలగింపు సమయంలో ప్రొఫైల్ ఫోన్, ఫోటో మరియు సేవ్ చేసిన ఖాతా వివరాలు తొలగిస్తాము. వర్తించే రికార్డు నిల్వ నియమాల ప్రకారం ఆర్డర్, చెల్లింపు మరియు సమ్మతి చరిత్రను ఉంచవచ్చు."}, {"మీ ఎంపికలు", "సంప్రదింపు ఎంపికలను చూడటానికి లేదా డేటా యాక్సెస్, సవరణ, తొలగింపు అభ్యర్థన చేయడానికి privacy preferences తెరవండి."}, {"ప్రశ్నలు లేదా ఫిర్యాదులు", "గోప్యతా ప్రశ్నను పంపండి; మా బృందం దాన్ని సరైన వ్యక్తికి చేరుస్తుంది."}}
	}
	return []localizedPolicySection{{"కథతో ప్రారంభించండి", "వర్గాలను చూడండి, కళాకారుల స్టోర్‌ఫ్రంట్‌లను బ్రౌజ్ చేసి మీ ఇల్లు లేదా దుస్తులకు సరిపోయే వస్తువులను ఎంచుకోండి."}, {"నమ్మకంతో కొనండి", "ఉత్పత్తి లిస్టింగ్‌లలో కళాకారుడి సమాచారం, ఉత్పత్తి వివరాలు, డెలివరీ అంచనాలు మరియు సంరక్షణ సూచనలు ఉంటాయి."}, {"ఇంకా సహాయం కావాలా?", "FAQs చదవండి లేదా మా బృందాన్ని సంప్రదించండి."}}
}

func faqEntries(language string) []localizedFAQEntry {
	switch supportedCustomerLanguage(language) {
	case "hi":
		return []localizedFAQEntry{{"उत्पाद हस्तनिर्मित है, यह कैसे पता चलेगा?", "हर कारीगर प्रोफ़ाइल में स्थान, प्रक्रिया और उत्पाद की कहानी साझा की जाती है।"}, {"डिलीवरी में कितना समय लगता है?", "उत्पाद डिलीवरी अनुमान और ऑर्डर ट्रैकिंग अपडेट देखें। वर्तमान निर्देश शिपिंग जानकारी में मिलेंगे।"}, {"क्या मैं ऑर्डर वापस कर सकता हूं?", "नुकसान, खराबी या गलत वस्तु मिलने पर डिलीवरी के 48 घंटे के भीतर अनबॉक्सिंग फोटो या वीडियो के साथ रिपोर्ट करें। पूरी जानकारी रिटर्न नीति में है।"}, {"क्या आप भारत में डिलीवरी करते हैं?", "हम भारत के सेवा योग्य PIN कोड पर डिलीवरी करते हैं। उत्पाद पेज या चेकआउट पर उपलब्धता जांचें।"}, {"Weevcrafts पर कैसे बेचें?", "विक्रेता आवेदन शुरू करें और सत्यापन दस्तावेज तैयार रखें।"}}
	case "te":
		return []localizedFAQEntry{{"ఉత్పత్తి హస్తకళతో చేసినదని ఎలా తెలుసుకోవాలి?", "ప్రతి కళాకారుడి ప్రొఫైల్‌లో వారి ప్రాంతం, ప్రక్రియ మరియు ఉత్పత్తి కథనం ఉంటుంది."}, {"డెలివరీకి ఎంత సమయం పడుతుంది?", "ఉత్పత్తి డెలివరీ అంచనా మరియు ఆర్డర్ ట్రాకింగ్ నవీకరణలను చూడండి. ప్రస్తుత సూచనలు షిప్పింగ్ సమాచారంలో ఉంటాయి."}, {"ఆర్డర్‌ను తిరిగి ఇవ్వవచ్చా?", "నష్టం, లోపం లేదా తప్పు వస్తువు వస్తే డెలివరీ తర్వాత 48 గంటల్లో అన్‌బాక్సింగ్ ఫోటో లేదా వీడియోతో నివేదించండి. పూర్తి వివరాలు రిటర్న్ విధానంలో ఉన్నాయి."}, {"భారతదేశంలో డెలివరీ చేస్తారా?", "భారతదేశంలోని సేవ అందుబాటులో ఉన్న PIN కోడ్‌లకు డెలివరీ చేస్తాము. ఉత్పత్తి పేజీ లేదా చెక్‌అవుట్‌లో లభ్యతను తనిఖీ చేయండి."}, {"Weevcraftsలో ఎలా అమ్మాలి?", "విక్రేత దరఖాస్తును ప్రారంభించి ధృవీకరణ పత్రాలను సిద్ధం చేసుకోండి."}}
	default:
		return []localizedFAQEntry{{"How do I know a product is handmade?", "Each maker profile shares their location, process and product story."}, {"How long does delivery take?", "Check the product delivery estimate and your saved order tracking updates. Current marketplace instructions appear in shipping information."}, {"Can I return an order?", "If you receive a damaged, defective, or incorrect product, report it within 48 hours of delivery with unboxing photos or video. See the returns and refunds policy for complete details."}, {"Do you deliver in India?", "We deliver to serviceable PIN codes across India. Check delivery availability on the product page or at checkout."}, {"How can I sell on Weevcrafts?", "Start your seller application and prepare your verification documents."}}
	}
}
