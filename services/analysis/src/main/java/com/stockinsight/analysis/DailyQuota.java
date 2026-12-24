package com.stockinsight.analysis;

import java.time.Instant;

record DailyQuota(int limit, int remaining, Instant resetsAt) {}
