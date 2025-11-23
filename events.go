package main

import (
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/bwmarrin/discordgo"
)

func interactionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionMessageComponent:
		handleButton(s, i)
	case discordgo.InteractionModalSubmit:
		handleModal(s, i)
	}
}

func handleButton(s *discordgo.Session, i *discordgo.InteractionCreate) {
	customID := i.MessageComponentData().CustomID
	parts := strings.SplitN(customID, "_", 4) // e.g. btn_whitelist_add_123 or mute_123
	
	var action, voiceChannelID string
	if strings.HasPrefix(customID, "mute_") || strings.HasPrefix(customID, "unmute_") {
		parts = strings.SplitN(customID, "_", 2)
		action = parts[0]
		voiceChannelID = parts[1]
	} else {
		// btn_whitelist_add_123 -> [btn, whitelist, add, 123]
		if len(parts) < 4 {
			return
		}
		action = parts[1] + "_" + parts[2] // whitelist_add
		voiceChannelID = parts[3]
	}

	// Check permission
	isOwner, err := IsOwner(voiceChannelID, i.Member.User.ID)
	if err != nil {
		log.Printf("Error checking owner: %v", err)
		respondError(s, i.Interaction, "Database error occurred.")
		return
	}

	if !isOwner {
		respondError(s, i.Interaction, "You are not an owner of this control panel.")
		return
	}

	switch action {
	case "mute", "unmute":
		handleMuteAction(s, i, action, voiceChannelID)
	case "whitelist_add":
		openAddModal(s, i, "whitelist", voiceChannelID, "Add to Whitelist")
	case "blacklist_add":
		openAddModal(s, i, "blacklist", voiceChannelID, "Add to Blacklist")
	case "owner_add":
		openAddModal(s, i, "owners", voiceChannelID, "Add Owner")
	case "whitelist_remove":
		openRemoveSelect(s, i, "whitelist", voiceChannelID, "Remove from Whitelist")
	case "blacklist_remove":
		openRemoveSelect(s, i, "blacklist", voiceChannelID, "Remove from Blacklist")
	case "owner_remove":
		openRemoveSelect(s, i, "owners", voiceChannelID, "Remove Owner")
	case "owner_list":
		handleList(s, i, "owners", voiceChannelID, "Owners")
	}
}

func handleMuteAction(s *discordgo.Session, i *discordgo.InteractionCreate, action, voiceChannelID string) {
	// Acknowledge interaction immediately
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags: discordgo.MessageFlagsEphemeral,
		},
	})

	mute := action == "mute"
	err := setChannelMute(s, i.GuildID, voiceChannelID, mute)
	
	msg := "✅ **Muted all players!** Shhh! 🤫"
	if !mute {
		msg = "🔊 **Unmuted all players!** Discuss! 🗣️"
	}

	if err != nil {
		log.Printf("Error setting mute state: %v", err)
		s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Content: &[]string{"❌ **Error performing action.** Check bot permissions."}[0],
		})
	} else {
		s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Content: &msg,
		})
	}
}

func openAddModal(s *discordgo.Session, i *discordgo.InteractionCreate, table, voiceChannelID, title string) {
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID: fmt.Sprintf("modal_add_%s_%s", table, voiceChannelID),
			Title:    title,
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.TextInput{
							CustomID:    "user_input",
							Label:       "User ID or Mention",
							Style:       discordgo.TextInputShort,
							Placeholder: "123456789 or @User",
							Required:    true,
							MinLength:   1,
							MaxLength:   30,
						},
					},
				},
			},
		},
	})
}

func openRemoveSelect(s *discordgo.Session, i *discordgo.InteractionCreate, table, voiceChannelID, placeholder string) {
	users, err := GetList(table, voiceChannelID)
	if err != nil {
		respondError(s, i.Interaction, "Error fetching list.")
		return
	}

	if len(users) == 0 {
		respondError(s, i.Interaction, "List is empty.")
		return
	}

	options := []discordgo.SelectMenuOption{}
	for _, userID := range users {
		// Try to resolve username if possible, otherwise use ID
		label := userID
		member, err := s.State.Member(i.GuildID, userID)
		if err == nil {
			label = member.User.Username
		}
		options = append(options, discordgo.SelectMenuOption{
			Label: label,
			Value: fmt.Sprintf("remove_%s_%s_%s", table, voiceChannelID, userID),
		})
		if len(options) >= 25 { break } // Limit to 25
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags: discordgo.MessageFlagsEphemeral,
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.SelectMenu{
							CustomID:    "select_remove",
							Placeholder: placeholder,
							Options:     options,
						},
					},
				},
			},
		},
	})
}

func handleModal(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ModalSubmitData()
	parts := strings.Split(data.CustomID, "_")
	// modal_add_whitelist_123 -> [modal, add, whitelist, 123]
	if len(parts) < 4 { return }
	
	table := parts[2]
	voiceChannelID := parts[3]
	input := data.Components[0].(*discordgo.ActionsRow).Components[0].(*discordgo.TextInput).Value

	// Clean ID
	userID := strings.TrimPrefix(strings.TrimSuffix(input, ">"), "<@")
	userID = strings.TrimPrefix(userID, "!") // Handle <@!ID>

	err := AddToList(table, voiceChannelID, userID)
	if err != nil {
		respondError(s, i.Interaction, "Error adding to database.")
		return
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Added <@%s> to %s.", userID, table),
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
}

func handleList(s *discordgo.Session, i *discordgo.InteractionCreate, table, voiceChannelID, title string) {
	users, err := GetList(table, voiceChannelID)
	if err != nil {
		respondError(s, i.Interaction, "Error fetching list.")
		return
	}

	content := fmt.Sprintf("**%s List:**\n", title)
	if len(users) == 0 {
		content += "(Empty)"
	} else {
		for _, uid := range users {
			content += fmt.Sprintf("- <@%s>\n", uid)
		}
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
}

func respondError(s *discordgo.Session, i *discordgo.Interaction, msg string) {
	s.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: msg,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
}

func setChannelMute(s *discordgo.Session, guildID, channelID string, mute bool) error {
	guild, err := s.State.Guild(guildID)
	if err != nil {
		return err
	}

	// Fetch lists
	whitelist, _ := GetList("whitelist", channelID)
	blacklist, _ := GetList("blacklist", channelID)

	// Helper to check list
	inList := func(list []string, target string) bool {
		for _, id := range list {
			if id == target { return true }
		}
		return false
	}

	var wg sync.WaitGroup
	// We iterate through voice states to find users in the channel
	for _, vs := range guild.VoiceStates {
		if vs.ChannelID == channelID {
			// Logic:
			// If Muting (mute=true): Skip if in Whitelist
			// If Unmuting (mute=false): Skip if in Blacklist
			
			if mute && inList(whitelist, vs.UserID) {
				continue
			}
			if !mute && inList(blacklist, vs.UserID) {
				continue
			}

			// Skip if already in desired state
			if vs.Mute == mute {
				continue
			}

			wg.Add(1)
			go func(userID string) {
				defer wg.Done()
				// Recover from panic in goroutine
				defer func() {
					if r := recover(); r != nil {
						log.Printf("Recovered from panic in mute goroutine: %v", r)
					}
				}()

				err := s.GuildMemberMute(guildID, userID, mute)
				if err != nil {
					log.Printf("Failed to %v user %s: %v", mute, userID, err)
				}
			}(vs.UserID)
		}
	}
	wg.Wait()
	return nil
}

func channelDelete(s *discordgo.Session, c *discordgo.ChannelDelete) {
	if c.Type == discordgo.ChannelTypeGuildVoice {
		err := DeleteConfig(c.ID)
		if err != nil {
			log.Printf("Error cleaning up config for deleted channel %s: %v", c.ID, err)
		} else {
			log.Printf("Cleaned up config for deleted channel %s", c.ID)
		}
	}
}
