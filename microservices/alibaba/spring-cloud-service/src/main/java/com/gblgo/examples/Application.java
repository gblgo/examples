// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package com.gblgo.examples;

import java.io.IOException;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.net.http.HttpTimeoutException;
import java.time.Duration;
import java.util.Map;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.cloud.client.loadbalancer.LoadBalancerClient;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
@RestController
public class Application {
    private static final Duration TIMEOUT = Duration.ofMillis(800);
    private final HttpClient http = HttpClient.newBuilder().connectTimeout(TIMEOUT).build();
    private final LoadBalancerClient balancer;

    public Application(LoadBalancerClient balancer) {
        this.balancer = balancer;
    }

    public static void main(String[] args) {
        SpringApplication.run(Application.class, args);
    }

    @GetMapping("/users/{id}")
    ResponseEntity<?> user(@PathVariable("id") long id,
            @RequestHeader(value = "X-Trace-Id", defaultValue = "") String trace) throws InterruptedException {
        if (id == 0) {
            return ResponseEntity.status(422).body(Map.of("code", "INVALID_USER"));
        }
        if (id == -1) {
            Thread.sleep(2000);
        }
        return ResponseEntity.ok(Map.of("id", id, "instance", "spring-cloud-service", "trace", trace));
    }

    @GetMapping("/interop/{id}")
    ResponseEntity<?> callGo(@PathVariable("id") long id,
            @RequestHeader(value = "X-Trace-Id", defaultValue = "") String trace) throws InterruptedException {
        // Resolve the Go service through Spring Cloud before sending the request.
        // 先通过 Spring Cloud 选择 Go 服务实例，再发起请求。
        var instance = balancer.choose("user-service");
        if (instance == null) {
            return ResponseEntity.status(503).body(Map.of("code", "NO_INSTANCE"));
        }
        var request = HttpRequest.newBuilder(instance.getUri().resolve("/users/" + id))
                .timeout(TIMEOUT).header("X-Trace-Id", trace).GET().build();
        try {
            var result = http.send(request, HttpResponse.BodyHandlers.ofByteArray());
            if (result.statusCode() == 200 || result.statusCode() == 422) {
                return ResponseEntity.status(result.statusCode()).contentType(MediaType.APPLICATION_JSON)
                        .body(result.body());
            }
            return ResponseEntity.status(502).body(Map.of("code", "UPSTREAM_ERROR"));
        } catch (HttpTimeoutException timeout) {
            return ResponseEntity.status(504).body(Map.of("code", "UPSTREAM_TIMEOUT"));
        } catch (IOException failure) {
            return ResponseEntity.status(502).body(Map.of("code", "UPSTREAM_ERROR"));
        }
    }
}
