package catalog

func tr(fr, en string) Text { return Text{"fr": fr, "en": en} }

// Example joue le registre rempli au démarrage : deux services, trois types de nœud et les opérateurs de l'ADR 0007.
func Example() Document {
	return Document{
		SchemaVersion: SchemaVersion,
		Languages:     []string{"fr", "en"},
		Services:      []Service{github(), discord()},
		ConditionOperators: map[string][]Operator{
			"string":      ops("equals", "not_equals", "contains", "not_contains", "is_empty", "is_not_empty"),
			"string_list": ops("contains", "not_contains", "is_empty", "is_not_empty"),
			"number":      ops("equals", "not_equals", "greater_than", "less_than"),
			"datetime":    ops("equals", "not_equals", "greater_than", "less_than"),
			"boolean":     ops("is_true", "is_false"),
		},
	}
}

// operators donne, pour chaque opérateur, son opérande, son nom et sa description en français puis en anglais. La
// description reprend le résultat sur une valeur manquante de l'ADR 0009.
var operators = map[string]struct {
	operand                      bool
	nameFR, nameEN               string
	descriptionFR, descriptionEN string
}{
	"equals": {true, "est égal à", "equals",
		"Vrai si la valeur est égale à celle de droite, faux si elle manque.",
		"True if the value equals the right-hand one, false if it is missing."},
	"not_equals": {true, "est différent de", "does not equal",
		"Vrai si la valeur diffère de celle de droite ou si elle manque.",
		"True if the value differs from the right-hand one or is missing."},
	"contains": {true, "contient", "contains",
		"Vrai si la valeur contient celle de droite, faux si elle manque.",
		"True if the value contains the right-hand one, false if it is missing."},
	"not_contains": {true, "ne contient pas", "does not contain",
		"Vrai si la valeur ne contient pas celle de droite ou si elle manque.",
		"True if the value does not contain the right-hand one or is missing."},
	"is_empty": {false, "est vide", "is empty",
		"Vrai si la valeur est vide ou si elle manque.",
		"True if the value is empty or missing."},
	"is_not_empty": {false, "n'est pas vide", "is not empty",
		"Vrai si la valeur n'est pas vide, faux si elle manque.",
		"True if the value is not empty, false if it is missing."},
	"greater_than": {true, "est supérieur à", "is greater than",
		"Vrai si la valeur est supérieure à celle de droite, faux si elle manque.",
		"True if the value is greater than the right-hand one, false if it is missing."},
	"less_than": {true, "est inférieur à", "is less than",
		"Vrai si la valeur est inférieure à celle de droite, faux si elle manque.",
		"True if the value is less than the right-hand one, false if it is missing."},
	"is_true": {false, "est vrai", "is true",
		"Vrai si la valeur est vraie. Faux si elle manque, tout comme « est faux ».",
		"True if the value is true. False if it is missing, as is “is false”."},
	"is_false": {false, "est faux", "is false",
		"Vrai si la valeur est fausse. Faux si elle manque, tout comme « est vrai ».",
		"True if the value is false. False if it is missing, as is “is true”."},
}

func ops(ids ...string) []Operator {
	out := make([]Operator, 0, len(ids))
	for _, id := range ids {
		o := operators[id]
		out = append(out, Operator{ID: id, Operand: o.operand, Name: tr(o.nameFR, o.nameEN),
			Description: tr(o.descriptionFR, o.descriptionEN)})
	}
	return out
}

func github() Service {
	repo := Param{ID: "repo", Type: "string", Required: true, Name: tr("Dépôt", "Repository"),
		Description: tr("Sous la forme propriétaire/dépôt", "As owner/repository")}
	return Service{
		ID: "github", Name: tr("GitHub", "GitHub"), Subscription: "oauth2",
		Description: tr("Issues et pull requests de vos dépôts", "Issues and pull requests of your repositories"),
		Actions: []Node{{
			ID: "github.issue_opened", Name: tr("Nouvelle issue", "New issue"),
			Description: tr("Une issue est ouverte dans le dépôt", "An issue is opened in the repository"),
			Params:      []Param{repo},
			Outputs: []Output{
				{ID: "title", Type: "string", Name: tr("Titre", "Title")},
				{ID: "body", Type: "string", Optional: true, Name: tr("Description", "Body")},
				{ID: "labels", Type: "string_list", Name: tr("Labels", "Labels")},
				{ID: "number", Type: "number", Name: tr("Numéro", "Number")},
				{ID: "url", Type: "string", Name: tr("Lien", "Link")},
			},
		}},
		Reactions: []Node{{
			ID: "github.comment_issue", Name: tr("Commenter une issue", "Comment on an issue"),
			Description: tr("Ajoute un commentaire à une issue ou une pull request", "Adds a comment to an issue or a pull request"),
			Params: []Param{repo,
				{ID: "number", Type: "number", Required: true, Name: tr("Numéro", "Number"), Description: tr("Numéro de l'issue", "Issue number")},
				{ID: "text", Type: "string", Required: true, Name: tr("Texte", "Text"), Description: tr("Contenu du commentaire", "Comment content")}},
			Outputs: []Output{{ID: "comment_url", Type: "string", Name: tr("Lien du commentaire", "Comment link")}},
		}},
	}
}

func discord() Service {
	return Service{
		ID: "discord", Name: tr("Discord", "Discord"), Subscription: "none",
		Description: tr("Messages dans les salons de votre serveur", "Messages in your server's channels"),
		Actions:     []Node{},
		Reactions: []Node{{
			ID: "discord.send_message", Name: tr("Envoyer un message", "Send a message"),
			Description: tr("Publie un message dans un salon", "Posts a message in a channel"),
			Params: []Param{
				{ID: "channel", Type: "string", Required: true, Name: tr("Salon", "Channel"), Description: tr("Identifiant du salon", "Channel ID")},
				{ID: "text", Type: "string", Required: true, Name: tr("Texte", "Text"), Description: tr("Contenu du message", "Message content")}},
			Outputs: []Output{{ID: "message_url", Type: "string", Name: tr("Lien du message", "Message link")}},
		}},
	}
}
