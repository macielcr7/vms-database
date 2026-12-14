package template

import (
	"fmt"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type Single struct {
	Subject  string
	Headline string
	Details  []string
}

type Digest struct {
	Subject string
	Summary string
	Lines   []string
}

// Escalated labels the operator-facing copy while keeping the stored incident
// and the webhook payload unchanged.
func Escalated(alert domainsystem.Alert) domainsystem.Alert {
	alert.Title = fmt.Sprintf("Aumento de gravidade do alerta #%d — %s", alert.ID, alert.Title)
	return alert
}

func RenderSingle(alert domainsystem.Alert) Single {
	title, headline := headlineForType(alert)
	return Single{
		Subject:  fmt.Sprintf("[%s] %s — %s", strings.ToUpper(string(alert.Severity)), title, alert.Title),
		Headline: headline,
		Details:  detailLines(alert),
	}
}

func RenderLifecycle(action string, alert domainsystem.Alert) Single {
	title, _ := headlineForType(alert)
	subjectLabel, headlineLabel := lifecycleLabels(action)
	details := detailLines(alert)
	switch strings.TrimSpace(strings.ToLower(action)) {
	case "acknowledged":
		if alert.AcknowledgedBy != nil {
			details = append(details, fmt.Sprintf("Acknowledged por usuário: %d", *alert.AcknowledgedBy))
		}
		if alert.AcknowledgedAt != nil {
			details = append(details, fmt.Sprintf("Acknowledged em: %s", alert.AcknowledgedAt.UTC().Format(time.RFC3339)))
		}
	case "resolved":
		if alert.ResolvedAt != nil {
			details = append(details, fmt.Sprintf("Resolvido em: %s", alert.ResolvedAt.UTC().Format(time.RFC3339)))
		}
	}
	return Single{
		Subject:  fmt.Sprintf("[%s] %s — %s — %s", strings.ToUpper(string(alert.Severity)), subjectLabel, title, alert.Title),
		Headline: fmt.Sprintf("%s: %s", headlineLabel, conciseLine(alert)),
		Details:  details,
	}
}

func RenderDigest(alerts []domainsystem.Alert) Digest {
	if len(alerts) == 0 {
		return Digest{}
	}

	maxSeverity := alerts[0].Severity
	counts := map[string]int{}
	order := make([]string, 0, len(alerts))
	lines := make([]string, 0, len(alerts))

	for _, alert := range alerts {
		if maxSeverity.LessThan(alert.Severity) {
			maxSeverity = alert.Severity
		}
		if counts[alert.AlertType] == 0 {
			order = append(order, alert.AlertType)
		}
		counts[alert.AlertType]++
		title, _ := headlineForType(alert)
		lines = append(lines, fmt.Sprintf("- [%s] %s", title, conciseLine(alert)))
	}

	parts := make([]string, 0, len(order))
	for _, alertType := range order {
		parts = append(parts, fmt.Sprintf("%s=%d", alertType, counts[alertType]))
	}

	return Digest{
		Subject: fmt.Sprintf("[%s] Digest de alertas — %d eventos", strings.ToUpper(string(maxSeverity)), len(alerts)),
		Summary: fmt.Sprintf("%d alertas agrupados (%s)", len(alerts), strings.Join(parts, ", ")),
		Lines:   lines,
	}
}

func headlineForType(alert domainsystem.Alert) (title string, headline string) {
	switch alert.AlertType {
	case "DVR_OFFLINE":
		return "DVR offline", fmt.Sprintf("DVR indisponível: %s", conciseLine(alert))
	case "CAMERA_OFFLINE":
		return "Câmera offline", fmt.Sprintf("Câmera indisponível: %s", conciseLine(alert))
	case domainsystem.DvrStorageFailure:
		return "Armazenamento do DVR", conciseLine(alert)
	case domainsystem.CameraRecordingStopped:
		return "Gravação local interrompida", conciseLine(alert)
	case "CONVERSION_FAILED":
		return "Conversão falhou", fmt.Sprintf("Falha de conversão: %s", conciseLine(alert))
	case "RECORDING_COVERAGE_GAP":
		return "Lacuna na gravação agendada", conciseLine(alert)
	case "RECORDING_COVERAGE_REVIEW":
		return "Revisar cobertura da gravação", conciseLine(alert)
	case "MEDIA_MISSING":
		return "Mídia ausente", fmt.Sprintf("Mídia ausente: %s", conciseLine(alert))
	case "STORAGE_WARNING":
		return "Alerta de storage", fmt.Sprintf("Alerta de storage: %s", conciseLine(alert))
	case "LEASE_CONFLICT_STORM":
		return "Conflito de ownership", fmt.Sprintf("Tempestade de conflito: %s", conciseLine(alert))
	default:
		return alert.AlertType, fmt.Sprintf("%s: %s", alert.AlertType, conciseLine(alert))
	}
}

func detailLines(alert domainsystem.Alert) []string {
	lines := []string{
		fmt.Sprintf("Tipo: %s", alert.AlertType),
		fmt.Sprintf("Severidade: %s", alert.Severity),
		fmt.Sprintf("Origem: %s", alert.Source),
		fmt.Sprintf("Título: %s", alert.Title),
		fmt.Sprintf("Mensagem: %s", alert.Message),
	}
	if alert.ResourceType != nil && alert.ResourceID != nil {
		lines = append(lines, fmt.Sprintf("Recurso: %s:%d", *alert.ResourceType, *alert.ResourceID))
	}
	return lines
}

func conciseLine(alert domainsystem.Alert) string {
	parts := make([]string, 0, 3)
	if alert.ResourceType != nil && alert.ResourceID != nil {
		parts = append(parts, fmt.Sprintf("%s:%d", *alert.ResourceType, *alert.ResourceID))
	}
	if alert.Title != "" {
		parts = append(parts, alert.Title)
	}
	if alert.Message != "" {
		parts = append(parts, alert.Message)
	}
	return strings.Join(parts, " — ")
}

func lifecycleLabels(action string) (subject string, headline string) {
	switch strings.TrimSpace(strings.ToLower(action)) {
	case "acknowledged":
		return "Reconhecido", "Alerta reconhecido"
	case "resolved":
		return "Resolvido", "Alerta resolvido"
	default:
		return "Atualizado", "Alerta atualizado"
	}
}
