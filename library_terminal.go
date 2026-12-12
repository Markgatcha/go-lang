package golang

// TerminalLibrary returns the component library the terminal renderer
// understands, with prop names and positional order following the OpenUI
// Lang default-library signatures. It is the terminal surface's analogue
// of lang-core's createLibrary(...): a LibrarySpec compiled in code.
func TerminalLibrary() *Library {
	lib := &Library{
		ID:        "go-lang-terminal",
		Version:   "1",
		Root:      "Stack",
		Functions: map[string]*Signature{},
		Actions:   map[string]*Signature{},
		byName:    map[string]*Component{},
	}
	add := func(name string, props ...Prop) {
		c := &Component{Name: name, Props: props}
		lib.Components = append(lib.Components, c)
		lib.byName[name] = c
	}
	req := func(name string) Prop { return Prop{Name: name, Required: true} }
	opt := func(name string) Prop { return Prop{Name: name} }
	bind := func(name string) Prop { return Prop{Name: name, Bindable: true} }

	add("Stack", req("children"), opt("direction"), opt("gap"), opt("align"), opt("justify"), opt("wrap"))
	add("Card", req("children"), opt("variant"), opt("direction"), opt("gap"), opt("align"), opt("justify"), opt("wrap"), opt("border"), opt("padding"))
	add("CardHeader", req("title"), opt("subtitle"))
	add("Header", req("title"), opt("subtitle"))
	add("TextContent", req("text"), opt("size"))
	add("Form", req("name"), opt("buttons"), opt("fields"))
	add("FormControl", req("label"), req("input"), opt("hint"))
	add("Input", req("name"), opt("placeholder"), opt("type"), opt("rules"), bind("value"))
	add("TextArea", req("name"), opt("placeholder"), opt("rows"), opt("rules"), bind("value"))
	add("Select", req("name"), req("items"), opt("placeholder"), opt("rules"), bind("value"), opt("size"))
	add("SelectItem", req("value"), opt("label"))
	add("DatePicker", req("name"), opt("mode"), opt("rules"), bind("value"))
	add("Button", req("label"), opt("action"), opt("variant"), opt("type"), opt("size"))
	add("Buttons", req("buttons"), opt("direction"))
	add("Tabs", req("items"), bind("value"))
	add("TabItem", req("value"), req("trigger"), req("content"))
	add("Table", req("columns"))
	add("Col", req("label"), opt("data"), opt("type"))
	add("EditableTable", opt("name"), opt("columns"), opt("data"))
	add("BarChart", req("labels"), req("series"), opt("variant"), opt("xLabel"), opt("yLabel"), opt("height"))
	add("LineChart", req("labels"), req("series"), opt("variant"), opt("xLabel"), opt("yLabel"), opt("height"))
	add("Series", opt("name"), opt("data"))
	add("Metric", req("label"), opt("value"), opt("trend"))
	add("Callout", req("variant"), opt("title"), opt("body"))
	add("Tag", req("label"), opt("icon"), opt("size"), opt("variant"))
	add("Modal", req("title"), bind("open"), opt("children"))
	add("Slider", opt("label"), bind("value"), opt("min"), opt("max"))
	add("CheckBoxGroup", opt("name"), req("items"), bind("value"))
	add("CheckBoxItem", opt("value"), opt("label"), opt("checked"))
	add("RadioGroup", opt("name"), req("items"), bind("value"))
	add("RadioItem", opt("value"), opt("label"), opt("checked"))
	add("SwitchGroup", opt("name"), req("items"), bind("value"))
	add("SwitchItem", opt("value"), opt("label"), opt("checked"))
	add("Image", opt("src"), opt("alt"))
	add("CodeBlock", req("code"), opt("language"))
	add("ListBlock", req("items"))
	add("ListItem", opt("text"))
	add("Steps", req("items"))
	add("Skeleton", opt("lines"))
	add("Label", req("text"))
	add("IconText", opt("icon"), opt("tone"), opt("size"), opt("title"), opt("subtitle"), opt("flag"), opt("layout"))
	add("Icon", opt("name"), opt("tone"))
	add("InlineHeader", req("title"), opt("subtitle"))
	add("Divider")
	add("Separator")
	add("Spacer", opt("count"))
	// Standard-library additions (upstream @openuidev/react-ui shapes):
	// dedicated terminal rendering for each lives in render.go /
	// components_extra.go; HTML counterparts in html.go.
	add("Text", opt("variant"), req("value"), opt("subtext"), opt("subtextVariant"), opt("size"))
	add("BoldText", opt("variant"), req("value"), opt("subtext"), opt("subtextVariant"), opt("size"))
	add("TextCallout", opt("variant"), opt("title"), opt("description"))
	add("TagBlock", req("tags"), opt("size"))
	add("Chips", req("name"), opt("type"), opt("items"), opt("rules"), bind("defaultValue"))
	add("ChipItem", req("value"), req("label"), opt("icon"), opt("disabled"))
	add("IconButton", req("name"), req("icon"), opt("action"), opt("variant"), opt("size"), opt("shape"))
	add("Accordion", req("items"))
	add("AccordionItem", req("value"), req("trigger"), req("content"))
	add("MetricIndicatorInline", req("value"), opt("subtext"), opt("trend"))
	add("MetricIndicatorWithStrikethrough", req("value"), opt("subtext"), opt("previousValue"), opt("trend"))
	add("HorizontalBarChart", req("labels"), req("series"), opt("variant"), opt("xLabel"), opt("yLabel"), opt("height"))
	add("PieChart", req("labels"), req("values"), opt("variant"), opt("appearance"))
	add("AreaChart", req("labels"), req("series"), opt("variant"), opt("xLabel"), opt("yLabel"), opt("height"))
	add("SingleStackedBarChart", req("labels"), req("values"))
	add("ImageBlock", req("src"), opt("alt"))
	add("ImageGallery", req("images"))
	add("ImageText", req("src"), opt("alt"), req("title"), opt("subtitle"), opt("bold"), opt("layout"), opt("imageSize"))
	add("ImageTextLarge", req("src"), opt("alt"), req("title"), opt("subtitle"), opt("bold"))
	add("StepsItem", req("title"), req("details"))
	add("OptionCard", req("value"), req("title"), opt("subtitle"), opt("topContent"), opt("disabled"))
	add("OptionCards", req("name"), opt("type"), opt("items"), opt("rules"), bind("defaultValue"))
	add("Carousel", req("children"))
	add("MarkDownRenderer", req("textMarkdown"), opt("variant"))
	add("EntityList", opt("rows"), opt("size"), opt("header"), opt("footer"))
	add("SnippetCardItem", opt("id"), req("lhs"), opt("rhs"))
	add("SnippetCardBlock", req("items"), opt("layout"), opt("responsive"), opt("action"), opt("gap"))
	add("OverviewCardItem", opt("id"), req("top"), opt("bottom"))
	add("OverviewCardBlock", req("items"), opt("layout"), opt("responsive"), opt("action"), opt("gap"))
	add("ContextCardItem", opt("id"), req("title"), opt("body"), opt("bgColor"), opt("bgImageSrc"), opt("bgImageAlt"))
	add("ContextCardBlock", req("items"), opt("layout"), opt("responsive"), opt("action"), opt("gap"))
	add("CompositeCardItem", opt("id"), opt("header"), opt("body"), opt("footer"))
	add("CompositeCardBlock", req("items"), opt("layout"), opt("responsive"), opt("action"), opt("gap"))
	add("VisualCardItem", req("body"), opt("id"), opt("bgImageSrc"), opt("tag"), opt("bgImageAlt"))
	add("VisualCardBlock", req("items"), opt("layout"), opt("responsive"), opt("action"), opt("gap"))
	add("Slice", req("category"), req("value"))
	add("Point", req("x"), req("y"), opt("z"))
	add("RadarChart", req("labels"), req("series"))
	add("RadialChart", req("labels"), req("values"))
	add("ScatterChart", req("datasets"), opt("xLabel"), opt("yLabel"))
	add("ScatterSeries", req("name"), req("points"))

	lib.Groups = []ComponentGroup{
		{Name: "Layout", Components: []string{"Stack", "Card", "CardHeader", "Header", "Modal", "Divider", "Separator", "Spacer"}},
		{Name: "Text", Components: []string{"TextContent", "Text", "BoldText", "TextCallout", "MarkDownRenderer", "TagBlock", "Label", "IconText", "InlineHeader", "CodeBlock", "Icon"}},
		{Name: "Layout sections", Components: []string{"Accordion", "AccordionItem", "Carousel"}},
		{Name: "Forms", Components: []string{"Form", "FormControl", "Input", "TextArea", "Select", "SelectItem", "Slider", "CheckBoxGroup", "CheckBoxItem", "RadioGroup", "RadioItem", "SwitchGroup", "SwitchItem", "Button", "Buttons", "Chips", "ChipItem", "IconButton", "OptionCards", "OptionCard", "DatePicker"}},
		{Name: "Data", Components: []string{"Table", "Col", "EditableTable", "BarChart", "LineChart", "HorizontalBarChart", "PieChart", "AreaChart", "SingleStackedBarChart", "Series", "RadarChart", "RadialChart", "ScatterChart", "ScatterSeries", "Metric", "MetricIndicatorInline", "MetricIndicatorWithStrikethrough"}},
		{Name: "Feedback", Components: []string{"Callout", "Tag", "Skeleton"}},
		{Name: "Media and lists", Components: []string{"Image", "ImageBlock", "ImageGallery", "ImageText", "ImageTextLarge", "ListBlock", "ListItem", "Steps", "StepsItem"}},
		{Name: "Navigation", Components: []string{"Tabs", "TabItem"}},
		{Name: "Cards", Components: []string{"SnippetCardBlock", "SnippetCardItem", "OverviewCardBlock", "OverviewCardItem", "ContextCardBlock", "ContextCardItem", "CompositeCardBlock", "CompositeCardItem", "VisualCardBlock", "VisualCardItem", "EntityList", "Slice", "Point"}},
	}
	lib.names = lib.Names()
	return lib
}
