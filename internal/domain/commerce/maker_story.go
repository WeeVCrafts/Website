package commerce

type MakerStoryInput struct {
	DisplayName, Location, Story, Technique, PortraitURL, Reason string
	CraftSpecialties                                             []string
	HasCraftSpecialties                                          bool
}
