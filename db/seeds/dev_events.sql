-- Datos demo para el entorno local.
-- Se actualizan en cada levantamiento para mantenerse dentro de los últimos 7 días.
INSERT INTO audit_events (
    event_id,
    timestamp,
    level,
    service,
    event_type,
    message,
    request_id,
    trace_id,
    source,
    metadata,
    received_at
)
VALUES
    (
        '550e8400-e29b-41d4-a716-446655440000',
        CURRENT_TIMESTAMP - INTERVAL '15 minutes',
        'info',
        'usuarios-service',
        'user.created',
        'Usuario creado correctamente',
        'demo-request-info',
        'demo-trace-001',
        'seed',
        '{"environment":"local","demo":true}'::jsonb,
        CURRENT_TIMESTAMP - INTERVAL '15 minutes'
    ),
    (
        '550e8400-e29b-41d4-a716-446655440001',
        CURRENT_TIMESTAMP - INTERVAL '1 hour',
        'warn',
        'pagos-service',
        'payment.retry',
        'Pago reintentado por respuesta temporal del proveedor',
        'demo-request-warn',
        'demo-trace-002',
        'seed',
        '{"environment":"local","attempt":2,"demo":true}'::jsonb,
        CURRENT_TIMESTAMP - INTERVAL '1 hour'
    ),
    (
        '550e8400-e29b-41d4-a716-446655440002',
        CURRENT_TIMESTAMP - INTERVAL '2 hours',
        'error',
        'notificaciones-service',
        'email.failed',
        'No fue posible entregar el correo de confirmación',
        'demo-request-error',
        'demo-trace-003',
        'seed',
        '{"environment":"local","provider":"smtp","demo":true}'::jsonb,
        CURRENT_TIMESTAMP - INTERVAL '2 hours'
    ),
    (
        '550e8400-e29b-41d4-a716-446655440003',
        CURRENT_TIMESTAMP - INTERVAL '1 day',
        'debug',
        'auditoria-service',
        'event.received',
        'Evento recibido desde un microservicio cliente',
        'demo-request-debug',
        'demo-trace-004',
        'seed',
        '{"environment":"local","demo":true}'::jsonb,
        CURRENT_TIMESTAMP - INTERVAL '1 day'
    ),
    (
        '550e8400-e29b-41d4-a716-446655440004',
        CURRENT_TIMESTAMP - INTERVAL '2 days',
        'fatal',
        'reportes-service',
        'worker.stopped',
        'El worker de reportes se detuvo inesperadamente',
        'demo-request-fatal',
        'demo-trace-005',
        'seed',
        '{"environment":"local","restart_required":true,"demo":true}'::jsonb,
        CURRENT_TIMESTAMP - INTERVAL '2 days'
    )
ON CONFLICT (event_id) DO UPDATE SET
    timestamp = EXCLUDED.timestamp,
    level = EXCLUDED.level,
    service = EXCLUDED.service,
    event_type = EXCLUDED.event_type,
    message = EXCLUDED.message,
    request_id = EXCLUDED.request_id,
    trace_id = EXCLUDED.trace_id,
    source = EXCLUDED.source,
    metadata = EXCLUDED.metadata,
    received_at = EXCLUDED.received_at;
