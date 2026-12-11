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
	add("Card", req("children"), opt("variant"), opt("direction"), opt("gap"), opt("align"), opt("justify"), opt("wrap"))
	add("CardHeader", req("title"), opt("subtitle"))
	add("Header", req("title"), opt("subtitle"))
	add("TextContent", req("text"), opt("size"))
	add("Form", req("name"), opt("buttons"), opt("fields"))
	add("FormControl", req("label"), req("input"), opt("hint"))
	add("Input", req("name"), opt("placeholder"), opt("type"), opt("rules"), bind("value"))
	add("TextArea", req("name"), opt("placeholder"), opt("rows"), opt("rules"), bind("value"))
	add("Select", req("name"), req("items"), opt("placeholder"), opt("rules"), bind("value"), opt("size"))
	add("SelectItem", req("value"), opt("label"))
	add("Button", req("label"), opt("action"), opt("variant"), opt("type"), opt("size"))
	add("Buttons", req("buttons"), opt("direction"))
	add("Tabs", req("items"))
	add("TabItem", req("value"), req("trigger"), req("content"))
	add("Table", req("columns"))
	add("Col", req("label"), opt("data"), opt("type"))
	add("BarChart", req("labels"), req("series"), opt("variant"), opt("xLabel"), opt("yLabel"), opt("height"))
	add("LineChart", req("labels"), req("series"), opt("variant"), opt("xLabel"), opt("yLabel"), opt("height"))
	add("Series", opt("name"), opt("data"))
	add("Metric", req("label"), opt("value"), opt("trend"))
	add("Callout", req("variant"), opt("title"), opt("body"))
	add("Tag", req("label"), opt("icon"), opt("size"), opt("variant"))
	add("Modal", req("title"), bind("open"), opt("children"))
	add("Slider", opt("label"), opt("value"), opt("min"), opt("max"))
	add("CheckBoxGroup", opt("name"), req("items"), opt("value"))
	add("CheckBoxItem", opt("value"), opt("label"), opt("checked"))
	add("RadioGroup", opt("name"), req("items"), opt("value"))
	add("RadioItem", opt("value"), opt("label"), opt("checked"))
	add("SwitchGroup", opt("name"), req("items"))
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

	lib.Groups = []ComponentGroup{
		{Name: "Layout", Components: []string{"Stack", "Card", "CardHeader", "Header", "Modal", "Divider", "Separator", "Spacer"}},
		{Name: "Text", Components: []string{"TextContent", "Label", "IconText", "InlineHeader", "CodeBlock", "Icon"}},
		{Name: "Forms", Components: []string{"Form", "FormControl", "Input", "TextArea", "Select", "SelectItem", "Slider", "CheckBoxGroup", "CheckBoxItem", "RadioGroup", "RadioItem", "SwitchGroup", "SwitchItem", "Button", "Buttons"}},
		{Name: "Data", Components: []string{"Table", "Col", "BarChart", "LineChart", "Series", "Metric"}},
		{Name: "Feedback", Components: []string{"Callout", "Tag", "Skeleton"}},
		{Name: "Media and lists", Components: []string{"Image", "ListBlock", "ListItem", "Steps"}},
		{Name: "Navigation", Components: []string{"Tabs", "TabItem"}},
	}
	lib.names = lib.Names()
	return lib
}
