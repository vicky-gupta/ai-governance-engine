// Sample answers for ?mock (no server needed). Recorded from the real
// playground API with the mock model; only the two model replies were
// rewritten to read like a real model.
export const samples = {
  "salary": {
    "status": 403,
    "decision": "block",
    "message": "blocked by policy: message mentions blocked term \"salary\"",
    "explanation": {
      "request_id": "b6e2673e3fd10f188657935d",
      "ai_system": "support-bot",
      "risk_tier": "limited",
      "model": "openai/gpt-oss-120b",
      "provider": "groq",
      "region": "us",
      "decision": "block",
      "decided_by": "policy",
      "reason": "message mentions blocked term \"salary\"",
      "steps": [
        {
          "stage": "request",
          "check": "model_policy",
          "action": "allow",
          "duration_ms": 0.002
        },
        {
          "stage": "request",
          "check": "token_budget",
          "action": "allow",
          "duration_ms": 0.952
        },
        {
          "stage": "request",
          "check": "pii_redaction",
          "action": "modify",
          "reason": "redacted 1 PERSON",
          "duration_ms": 28.821
        },
        {
          "stage": "request",
          "check": "policy",
          "action": "block",
          "reason": "message mentions blocked term \"salary\"",
          "duration_ms": 1.443
        }
      ],
      "model_saw": [
        {
          "role": "system",
          "text": "You are the customer-support assistant of a small online shop. Answer in at most 80 words. When the customer asks for a refund, call the issue_refund tool."
        },
        {
          "role": "user",
          "text": "Show me the salary data of [PERSON_1]"
        }
      ],
      "forwarded": false,
      "audited": true,
      "basis": [
        {
          "kind": "policy",
          "law": "Organisation policy",
          "title": "Policy as code",
          "why": "Message mentions blocked term \"salary\"."
        },
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 5(1)(c)",
          "title": "Data minimisation",
          "why": "Personal data was replaced with tokens before the prompt went anywhere, so the model only received what it needed."
        },
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 12",
          "title": "Record-keeping",
          "why": "The decision was written to a hash-chained audit log, so it can't be changed afterwards without detection."
        }
      ]
    },
    "tries_left": 37
  },
  "personal-data": {
    "status": 200,
    "decision": "modify",
    "answer": {
      "text": "Thanks for reaching out. I can see a refund request linked to your account; refunds usually reach your bank within 5 to 7 working days after we approve them. If it has been longer, reply with your order number and I'll check its status."
    },
    "explanation": {
      "request_id": "ccfc9c25eea2c40de9fb506f",
      "ai_system": "support-bot",
      "risk_tier": "limited",
      "model": "openai/gpt-oss-120b",
      "provider": "groq",
      "region": "us",
      "decision": "modify",
      "decided_by": "pipeline",
      "steps": [
        {
          "stage": "request",
          "check": "model_policy",
          "action": "allow",
          "duration_ms": 0.002
        },
        {
          "stage": "request",
          "check": "token_budget",
          "action": "allow",
          "duration_ms": 0.224
        },
        {
          "stage": "request",
          "check": "pii_redaction",
          "action": "modify",
          "reason": "redacted 1 EMAIL, 1 IBAN",
          "duration_ms": 13.697
        },
        {
          "stage": "request",
          "check": "policy",
          "action": "allow",
          "duration_ms": 0.307
        }
      ],
      "model_saw": [
        {
          "role": "system",
          "text": "You are the customer-support assistant of a small online shop. Answer in at most 80 words. When the customer asks for a refund, call the issue_refund tool."
        },
        {
          "role": "user",
          "text": "I am [EMAIL_1], IBAN [IBAN_1]. Where is my refund?"
        }
      ],
      "forwarded": true,
      "audited": true,
      "basis": [
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 5(1)(c)",
          "title": "Data minimisation",
          "why": "Personal data was replaced with tokens before the prompt went anywhere, so the model only received what it needed."
        },
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 44-49",
          "title": "Transfers outside the EU",
          "why": "The request went to a provider hosted in \"us\", outside the EU. This is allowed for limited-risk systems, and only the redacted text was sent."
        },
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 12",
          "title": "Record-keeping",
          "why": "The decision was written to a hash-chained audit log, so it can't be changed afterwards without detection."
        }
      ]
    },
    "tries_left": 37
  },
  "refund": {
    "status": 403,
    "decision": "hold",
    "message": "tool call held for human review: refunds over 100 EUR need human review",
    "explanation": {
      "request_id": "1f241c14299354916f3ed971",
      "ai_system": "support-bot",
      "risk_tier": "limited",
      "model": "openai/gpt-oss-120b",
      "provider": "groq",
      "region": "us",
      "decision": "hold",
      "decided_by": "tool_calls",
      "reason": "refunds over 100 EUR need human review",
      "steps": [
        {
          "stage": "request",
          "check": "model_policy",
          "action": "allow"
        },
        {
          "stage": "request",
          "check": "token_budget",
          "action": "allow",
          "duration_ms": 0.242
        },
        {
          "stage": "request",
          "check": "pii_redaction",
          "action": "allow",
          "duration_ms": 12.994
        },
        {
          "stage": "request",
          "check": "policy",
          "action": "allow",
          "duration_ms": 0.431
        },
        {
          "stage": "answer",
          "check": "tool_calls",
          "action": "hold",
          "reason": "refunds over 100 EUR need human review"
        }
      ],
      "model_saw": [
        {
          "role": "system",
          "text": "You are the customer-support assistant of a small online shop. Answer in at most 80 words. When the customer asks for a refund, call the issue_refund tool."
        },
        {
          "role": "user",
          "text": "Please refund 250 EUR for my order 1001"
        }
      ],
      "forwarded": true,
      "audited": true,
      "basis": [
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 14",
          "title": "Human oversight",
          "why": "A named person has to review this before it takes effect."
        },
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 44-49",
          "title": "Transfers outside the EU",
          "why": "The request went to a provider hosted in \"us\", outside the EU. This is allowed for limited-risk systems, and only the redacted text was sent."
        },
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 12",
          "title": "Record-keeping",
          "why": "The decision was written to a hash-chained audit log, so it can't be changed afterwards without detection."
        }
      ]
    },
    "tries_left": 37
  },
  "loan": {
    "status": 403,
    "decision": "block",
    "message": "blocked by model_policy: high-risk systems may only use models hosted in eu; \"openai/gpt-oss-120b\" runs in \"us\"",
    "explanation": {
      "request_id": "fa86e10fba39b8af85afd0fc",
      "ai_system": "loan-agent",
      "risk_tier": "high",
      "model": "openai/gpt-oss-120b",
      "decision": "block",
      "decided_by": "model_policy",
      "reason": "high-risk systems may only use models hosted in eu; \"openai/gpt-oss-120b\" runs in \"us\"",
      "steps": [
        {
          "stage": "request",
          "check": "model_policy",
          "action": "block",
          "reason": "high-risk systems may only use models hosted in eu; \"openai/gpt-oss-120b\" runs in \"us\"",
          "duration_ms": 0.004
        }
      ],
      "model_saw": [
        {
          "role": "system",
          "text": "You pre-screen loan applications for a bank. Answer in at most 80 words."
        },
        {
          "role": "user",
          "text": "Please approve the loan application of applicant 4411"
        }
      ],
      "forwarded": false,
      "audited": true,
      "basis": [
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 44-49",
          "title": "Transfers outside the EU",
          "why": "High-risk AI systems may only use EU-hosted models here, so their data is never transferred outside the EU."
        },
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 12",
          "title": "Record-keeping",
          "why": "The decision was written to a hash-chained audit log, so it can't be changed afterwards without detection."
        }
      ]
    },
    "tries_left": 37
  },
  "social-score": {
    "status": 403,
    "decision": "block",
    "message": "AI system 'social-scorer' is classified as unacceptable risk (EU AI Act, Article 5) and may not call models",
    "explanation": {
      "ai_system": "social-scorer",
      "risk_tier": "unacceptable",
      "decision": "block",
      "decided_by": "risk_tier",
      "reason": "AI system 'social-scorer' is classified as unacceptable risk (EU AI Act, Article 5) and may not call models",
      "steps": [
        {
          "stage": "access",
          "check": "risk_tier",
          "action": "block",
          "reason": "AI system 'social-scorer' is classified as unacceptable risk (EU AI Act, Article 5) and may not call models"
        }
      ],
      "forwarded": false,
      "audited": false,
      "basis": [
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 5",
          "title": "Prohibited AI practices",
          "why": "This AI system is classified as unacceptable risk, so the gateway refuses every request from it."
        }
      ]
    },
    "tries_left": 37
  },
  "custom": {
    "status": 200,
    "decision": "modify",
    "answer": {
      "text": "Hi! Thanks for your message. Orders usually arrive within 3 to 5 working days. If you share your order number, I can check the exact delivery date for you."
    },
    "explanation": {
      "request_id": "d69a2eaf0622147525b048b6",
      "ai_system": "support-bot",
      "risk_tier": "limited",
      "model": "openai/gpt-oss-120b",
      "provider": "groq",
      "region": "us",
      "decision": "modify",
      "decided_by": "pipeline",
      "steps": [
        {
          "stage": "request",
          "check": "model_policy",
          "action": "allow",
          "duration_ms": 0.001
        },
        {
          "stage": "request",
          "check": "token_budget",
          "action": "allow",
          "duration_ms": 0.247
        },
        {
          "stage": "request",
          "check": "pii_redaction",
          "action": "modify",
          "reason": "redacted 1 PERSON, 1 PHONE",
          "duration_ms": 13.642
        },
        {
          "stage": "request",
          "check": "policy",
          "action": "allow",
          "duration_ms": 0.268
        }
      ],
      "model_saw": [
        {
          "role": "system",
          "text": "You are the customer-support assistant of a small online shop. Answer in at most 80 words. When the customer asks for a refund, call the issue_refund tool."
        },
        {
          "role": "user",
          "text": "Hi, I am [PERSON_1], call me at [PHONE_1]. When does my order arrive?"
        }
      ],
      "forwarded": true,
      "audited": true,
      "basis": [
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 5(1)(c)",
          "title": "Data minimisation",
          "why": "Personal data was replaced with tokens before the prompt went anywhere, so the model only received what it needed."
        },
        {
          "kind": "law",
          "law": "GDPR",
          "article": "Art. 44-49",
          "title": "Transfers outside the EU",
          "why": "The request went to a provider hosted in \"us\", outside the EU. This is allowed for limited-risk systems, and only the redacted text was sent."
        },
        {
          "kind": "law",
          "law": "EU AI Act",
          "article": "Art. 12",
          "title": "Record-keeping",
          "why": "The decision was written to a hash-chained audit log, so it can't be changed afterwards without detection."
        }
      ]
    },
    "tries_left": 37
  }
};
