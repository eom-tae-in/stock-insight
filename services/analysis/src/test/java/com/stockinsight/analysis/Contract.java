package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import com.atlassian.oai.validator.OpenApiInteractionValidator;
import com.atlassian.oai.validator.model.Request;
import com.atlassian.oai.validator.model.SimpleRequest;
import com.atlassian.oai.validator.model.SimpleResponse;
import com.atlassian.oai.validator.report.LevelResolverFactory;
import java.net.URI;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import org.springframework.web.util.UriComponentsBuilder;
import org.springframework.web.util.UriUtils;

/** contracts/의 약속서 하나. 주고받은 것이 약속과 같은지 본다. */
final class Contract {
    private final OpenApiInteractionValidator validator;

    Contract(String service) {
        validator = OpenApiInteractionValidator
                .createFor(file(service + "/api/openapi.yaml").toUri().toString())
                .withLevelResolver(LevelResolverFactory.withAdditionalPropertiesIgnored()) // 항목 추가는 약속을 깨지 않는다
                .build();
    }

    static Path file(String path) {
        return Path.of("../../contracts").resolve(path).toAbsolutePath().normalize();
    }

    void checkRequest(String method, URI uri, Map<String, List<String>> headers, String body) {
        SimpleRequest.Builder request = new SimpleRequest.Builder(Request.Method.valueOf(method), uri.getPath());
        UriComponentsBuilder.fromUri(uri).build(true).getQueryParams().forEach((name, values) -> request.withQueryParam(
                name, values.stream().map(value -> UriUtils.decode(value, "UTF-8")).toList()));
        headers.forEach(request::withHeader);
        if (!body.isEmpty()) {
            request.withBody(body);
        }
        assertThat(validator.validateRequest(request.build()).getMessages())
                .as("%s %s %s", method, uri, body)
                .isEmpty();
    }

    void checkResponse(String method, URI uri, int status, Map<String, List<String>> headers, String body) {
        SimpleResponse.Builder response = SimpleResponse.Builder.status(status);
        headers.forEach(response::withHeader);
        if (!body.isEmpty()) {
            response.withBody(body);
        }
        assertThat(validator.validateResponse(uri.getPath(), Request.Method.valueOf(method), response.build())
                        .getMessages())
                .as("%s %s %d %s", method, uri, status, body)
                .isEmpty();
    }
}
