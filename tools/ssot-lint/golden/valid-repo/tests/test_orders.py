from hypothesis import given, strategies as st

from src.worker.orders import OrderService


# @covers(order-core/FT-01)
def test_ft01_create_order():
    svc = OrderService()
    order = svc.create(100)
    assert order["amount"] == 100
    assert len(svc.orders) == 1


# @covers(order-core/FT-02)
def test_ft02_reject_non_positive_amount():
    svc = OrderService()
    raised = False
    try:
        svc.create(0)
    except ValueError:
        raised = True
    assert raised is True
    assert len(svc.orders) == 0


# @covers(order-core/PBT-01)
@given(amount=st.integers(max_value=0))
def test_pbt01_non_positive_never_persisted(amount: int):
    svc = OrderService()
    rejected = False
    try:
        svc.create(amount)
    except ValueError:
        rejected = True
    assert rejected is True
    assert len(svc.orders) == 0
