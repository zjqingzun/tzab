package main

type Document struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Classification string `json:"classification"`
}

var documents = []Document{
	{
		ID:             "doc-001",
		Name:           "Network Security",
		Description:    "Basic concepts of network security.",
		Classification: "INTERNAL",
	},
	{
		ID:             "doc-002",
		Name:           "Zero Trust Architecture",
		Description:    "Overview of Zero Trust Architecture.",
		Classification: "CONFIDENTIAL",
	},
	{
		ID:             "doc-003",
		Name:           "System Administration",
		Description:    "Internal system administration documentation.",
		Classification: "INTERNAL",
	},
}
