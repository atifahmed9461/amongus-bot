package main

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"github.com/bwmarrin/discordgo"
)

func messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.ID == s.State.User.ID {
		return
	}

	if strings.HasPrefix(m.Content, "!setaus") {
		handleSetAus(s, m)
	} else if strings.HasPrefix(m.Content, "!addowner") {
		handleAddOwner(s, m)
	}
}

func handleSetAus(s *discordgo.Session, m *discordgo.MessageCreate) {
	var voiceChannelID string
	args := strings.Fields(m.Content)

	// Case 1: Argument provided (!setaus <ID/Mention>)
	if len(args) >= 2 {
		input := args[1]
		voiceChannelID = strings.TrimPrefix(strings.TrimSuffix(input, ">"), "<#")
	} else {
		// Case 2: No argument provided (!setaus)
		// Check if the current channel is a voice channel (built-in text chat)
		channel, err := s.Channel(m.ChannelID)
		if err != nil {
			s.ChannelMessageSend(m.ChannelID, "Error retrieving channel info.")
			return
		}

		if channel.Type == discordgo.ChannelTypeGuildVoice {
			voiceChannelID = channel.ID
		} else {
			// Optional: Check if user is in a VC and use that? 
			// For now, let's stick to the request: "if I use this cmd ... in VC Open-Chat"
			s.ChannelMessageSend(m.ChannelID, "Usage: `!setaus <Voice Channel ID or Mention>` or run inside a Voice Channel's chat.")
			return
		}
	}

	// Validate channel
	channel, err := s.Channel(voiceChannelID)
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Error retrieving channel. Make sure the ID is correct and I have view permissions.")
		return
	}

	if channel.Type != discordgo.ChannelTypeGuildVoice {
		s.ChannelMessageSend(m.ChannelID, "The provided channel is not a voice channel.")
		return
	}

	// Find associated text chat
	// 1. Try the channel itself (Voice channels have text now)
	// 2. If not, try to find a text channel in the same category with a similar name (fallback)
	// For this implementation, we will send the controls to the channel where the command was run IF it's the voice channel's text chat,
	// OR we will try to send it to the voice channel's built-in text chat.
	// The prompt says: "send a message ... to the voice channel's associated text chat"
	
	targetTextChannelID := channel.ID // Default to the voice channel itself (built-in chat)

	// Create buttons
	// Row 1: Mute/Unmute
	row1 := discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Mute All",
				Style:    discordgo.DangerButton,
				CustomID: fmt.Sprintf("mute_%s", voiceChannelID),
			},
			discordgo.Button{
				Label:    "Unmute All",
				Style:    discordgo.SuccessButton,
				CustomID: fmt.Sprintf("unmute_%s", voiceChannelID),
			},
		},
	}

	// Row 2: Whitelist/Blacklist
	row2 := discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Whitelist Add",
				Style:    discordgo.SecondaryButton,
				CustomID: fmt.Sprintf("btn_whitelist_add_%s", voiceChannelID),
				Emoji:    &discordgo.ComponentEmoji{Name: "🛡️"},
			},
			discordgo.Button{
				Label:    "Whitelist Remove",
				Style:    discordgo.SecondaryButton,
				CustomID: fmt.Sprintf("btn_whitelist_remove_%s", voiceChannelID),
			},
			discordgo.Button{
				Label:    "Blacklist Add",
				Style:    discordgo.SecondaryButton,
				CustomID: fmt.Sprintf("btn_blacklist_add_%s", voiceChannelID),
				Emoji:    &discordgo.ComponentEmoji{Name: "🚫"},
			},
			discordgo.Button{
				Label:    "Blacklist Remove",
				Style:    discordgo.SecondaryButton,
				CustomID: fmt.Sprintf("btn_blacklist_remove_%s", voiceChannelID),
			},
		},
	}

	// Row 3: Owner Management
	row3 := discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Add Owner",
				Style:    discordgo.PrimaryButton,
				CustomID: fmt.Sprintf("btn_owner_add_%s", voiceChannelID),
				Emoji:    &discordgo.ComponentEmoji{Name: "👑"},
			},
			discordgo.Button{
				Label:    "Remove Owner",
				Style:    discordgo.PrimaryButton,
				CustomID: fmt.Sprintf("btn_owner_remove_%s", voiceChannelID),
			},
			discordgo.Button{
				Label:    "List Owners",
				Style:    discordgo.PrimaryButton,
				CustomID: fmt.Sprintf("btn_owner_list_%s", voiceChannelID),
			},
		},
	}

	// Create Embed
	embed := &discordgo.MessageEmbed{
		Title:       "🚀 Among Us Control Panel",
		Description: "Manage voice channel mute states for your game.",
		Color:       0xE74C3C, // Red color
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   "🎤 Voice Channel",
				Value:  fmt.Sprintf("<#%s>", voiceChannelID),
				Inline: true,
			},
			{
				Name:   "👑 Owner",
				Value:  fmt.Sprintf("<@%s>", m.Author.ID),
				Inline: true,
			},
			{
				Name:   "🎮 Status",
				Value:  "Ready to play!",
				Inline: false,
			},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Created by atifahmed143 • Use the buttons below to control mute state.",
		},
	}

	msg, err := s.ChannelMessageSendComplex(targetTextChannelID, &discordgo.MessageSend{
		Embed:      embed,
		Components: []discordgo.MessageComponent{row1, row2, row3},
	})
	if err != nil {
		// Fallback: If we can't send to the VC ID, maybe it's an older guild or permissions issue.
		// Try sending to the channel where command was invoked.
		log.Printf("Failed to send to VC chat: %v. Falling back to command channel.", err)
		msg, err = s.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
			Content: fmt.Sprintf("⚠️ Could not send to VC chat. Using this channel instead."),
			Embed:      embed,
			Components: []discordgo.MessageComponent{row1, row2, row3},
		})
		if err != nil {
			s.ChannelMessageSend(m.ChannelID, "Error sending control message.")
			log.Printf("Error sending control message: %v", err)
			return
		}
	}

	// Store in DB
	err = AddConfig(voiceChannelID, m.GuildID, msg.ID)
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Error saving configuration to database.")
		log.Printf("DB Error: %v", err)
		return
	}

	// Add caller as owner
	err = AddOwner(voiceChannelID, m.Author.ID)
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Error adding you as owner.")
		log.Printf("DB Error: %v", err)
		return
	}

	s.ChannelMessageSend(m.ChannelID, fmt.Sprintf("Setup complete for <#%s>! Controls sent.", voiceChannelID))
}

func handleAddOwner(s *discordgo.Session, m *discordgo.MessageCreate) {
	args := strings.Fields(m.Content)
	if len(args) < 2 {
		s.ChannelMessageSend(m.ChannelID, "Usage: `!addowner @user`")
		return
	}

	// We need to know WHICH voice channel context we are in.
	// The prompt implies we should know the "current voice channel configuration".
	// This is ambiguous if run in a random text channel. 
	// We will assume the user must be in the voice channel OR we check if the text channel is linked to a VC.
	// For simplicity and robustness, let's check if the user is in a VC that is configured.
	
	// Find user's current voice channel
	guild, err := s.State.Guild(m.GuildID)
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Error retrieving guild info.")
		return
	}

	var userVoiceChannelID string
	for _, vs := range guild.VoiceStates {
		if vs.UserID == m.Author.ID {
			userVoiceChannelID = vs.ChannelID
			break
		}
	}

	if userVoiceChannelID == "" {
		s.ChannelMessageSend(m.ChannelID, "You must be in the configured voice channel to add owners.")
		return
	}

	// Check if this VC is configured
	_, _, err = GetConfig(userVoiceChannelID)
	if err != nil {
		if err == sql.ErrNoRows {
			s.ChannelMessageSend(m.ChannelID, "This voice channel is not configured for Among Us bot.")
		} else {
			s.ChannelMessageSend(m.ChannelID, "Database error.")
			log.Printf("DB Error: %v", err)
		}
		return
	}

	// Check if caller is owner
	isOwner, err := IsOwner(userVoiceChannelID, m.Author.ID)
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Database error.")
		return
	}
	if !isOwner {
		s.ChannelMessageSend(m.ChannelID, "You are not an owner of this voice channel configuration.")
		return
	}

	// Add new owner
	if len(m.Mentions) == 0 {
		s.ChannelMessageSend(m.ChannelID, "Please mention a user to add.")
		return
	}
	newOwner := m.Mentions[0]

	err = AddOwner(userVoiceChannelID, newOwner.ID)
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Error adding new owner.")
		log.Printf("DB Error: %v", err)
		return
	}

	s.ChannelMessageSend(m.ChannelID, fmt.Sprintf("Added %s as an owner for <#%s>.", newOwner.Mention(), userVoiceChannelID))
}
